package database

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func Connect() (*sqlx.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/pos_db?sslmode=disable"
	}

	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("database connection failed: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(1 * time.Minute)

	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migration failed: %w", err)
	}

	return db, nil
}

func migrate(db *sqlx.DB) error {
	schemas := []string{
		schemaV1,
		schemaShops,
		schemaShopSettings,
		schemaUsersV2,
		schemaTenantIsolation,
		schemaSuperAdmin,
		schemaMpesa,
		schemaSaleReceiptDate,
		schemaPerformanceIndexes,
	}

	for i, s := range schemas {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("apply database schema migration %d: %w", i+1, err)
		}
	}

	// Recover a default tenant only for databases that already contain legacy shop data.
	var shopID string
	err := db.Get(&shopID, `SELECT id FROM shops ORDER BY created_at ASC LIMIT 1`)
	if err == sql.ErrNoRows {
		var hasTenantRecords bool
		if err := db.Get(&hasTenantRecords, `SELECT
			EXISTS(SELECT 1 FROM users WHERE role <> 'super_admin') OR
			EXISTS(SELECT 1 FROM categories) OR EXISTS(SELECT 1 FROM products) OR
			EXISTS(SELECT 1 FROM customers) OR EXISTS(SELECT 1 FROM suppliers) OR
			EXISTS(SELECT 1 FROM sales) OR EXISTS(SELECT 1 FROM purchases) OR
			EXISTS(SELECT 1 FROM stock_adjustments) OR EXISTS(SELECT 1 FROM shifts) OR
			EXISTS(SELECT 1 FROM mpesa_transactions)`); err != nil {
			return fmt.Errorf("check for legacy shop data: %w", err)
		}
		if hasTenantRecords {
			shopID = uuid.New().String()
			if _, err := db.Exec(`INSERT INTO shops (id, name, business_type) VALUES ($1, $2, $3)`, shopID, "Default Shop", "retail"); err != nil {
				return fmt.Errorf("create default shop: %w", err)
			}
			if _, err := db.Exec(`INSERT INTO shop_settings (id, shop_id, tax_rate, receipt_footer) VALUES ($1, $2, $3, $4)`, uuid.New().String(), shopID, 0, "Thank you for your business!"); err != nil {
				return fmt.Errorf("create default shop settings: %w", err)
			}
		} else {
			shopID = ""
		}
	} else if err != nil {
		return fmt.Errorf("find default shop: %w", err)
	}

	// Legacy installs had no shop IDs. Keep their records together in the default shop,
	// while preserving the intentionally shop-less platform super-admin account.
	legacyAssignments := []struct {
		table string
		where string
	}{
		{"users", `(shop_id IS NULL OR shop_id = '') AND role <> 'super_admin'`},
		{"categories", `shop_id IS NULL OR shop_id = ''`},
		{"products", `shop_id IS NULL OR shop_id = ''`},
		{"customers", `shop_id IS NULL OR shop_id = ''`},
		{"suppliers", `shop_id IS NULL OR shop_id = ''`},
		{"sales", `shop_id IS NULL OR shop_id = ''`},
		{"sale_items", `shop_id IS NULL OR shop_id = ''`},
		{"purchases", `shop_id IS NULL OR shop_id = ''`},
		{"purchase_items", `shop_id IS NULL OR shop_id = ''`},
		{"stock_adjustments", `shop_id IS NULL OR shop_id = ''`},
		{"shifts", `shop_id IS NULL OR shop_id = ''`},
		{"mpesa_transactions", `shop_id IS NULL OR shop_id = ''`},
	}
	for _, assignment := range legacyAssignments {
		query := fmt.Sprintf(`UPDATE %s SET shop_id = $1 WHERE %s`, assignment.table, assignment.where)
		if _, err := db.Exec(query, shopID); err != nil {
			return fmt.Errorf("assign legacy %s to default shop: %w", assignment.table, err)
		}
	}
	if _, err := db.Exec(`
		UPDATE products p
		SET category_id = NULL
		FROM categories c
		WHERE p.category_id = c.id AND p.shop_id IS DISTINCT FROM c.shop_id
	`); err != nil {
		return fmt.Errorf("remove cross-shop product categories: %w", err)
	}
	if _, err := db.Exec(schemaShopProductUniqueness); err != nil {
		return fmt.Errorf("migrate shop-scoped product barcode and SKU indexes: %w", err)
	}
	if _, err := db.Exec(`UPDATE shops s SET last_activity_at = (SELECT MAX(created_at) FROM sales WHERE shop_id = s.id) WHERE last_activity_at IS NULL AND EXISTS (SELECT 1 FROM sales WHERE shop_id = s.id)`); err != nil {
		return fmt.Errorf("initialize shop activity from existing sales: %w", err)
	}

	return nil
}

const schemaSaleReceiptDate = `
ALTER TABLE sales ADD COLUMN IF NOT EXISTS receipt_date DATE;
`

const schemaPerformanceIndexes = `
CREATE INDEX IF NOT EXISTS idx_sales_shop_created_at
	ON sales (shop_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sales_completed_shop_created_at
	ON sales (shop_id, created_at DESC) WHERE status = 'completed';
CREATE INDEX IF NOT EXISTS idx_products_shop_active_name
	ON products (shop_id, is_active, name);
CREATE INDEX IF NOT EXISTS idx_sale_items_sale_product
	ON sale_items (sale_id, product_id);
DO $$
BEGIN
	CREATE EXTENSION IF NOT EXISTS pg_trgm;
	CREATE INDEX IF NOT EXISTS idx_products_name_trgm
		ON products USING GIN (name gin_trgm_ops) WHERE is_active = TRUE;
	CREATE INDEX IF NOT EXISTS idx_products_sku_trgm
		ON products USING GIN (sku gin_trgm_ops) WHERE is_active = TRUE;
EXCEPTION WHEN insufficient_privilege OR undefined_object THEN
	RAISE NOTICE 'pg_trgm unavailable; product substring search will use the regular query plan';
END $$;
`

const schemaShopProductUniqueness = `
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_barcode_key;
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_sku_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_products_shop_barcode_unique
	ON products (shop_id, barcode)
	WHERE shop_id IS NOT NULL AND barcode IS NOT NULL AND BTRIM(barcode) <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_products_shop_sku_unique
	ON products (shop_id, sku)
	WHERE shop_id IS NOT NULL AND sku IS NOT NULL AND BTRIM(sku) <> '';
`

const schemaV1 = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	email TEXT UNIQUE NOT NULL,
	password TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'cashier',
	is_active BOOLEAN NOT NULL DEFAULT TRUE,
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS categories (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS products (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	barcode TEXT UNIQUE,
	sku TEXT UNIQUE,
	category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
	buying_price DOUBLE PRECISION NOT NULL DEFAULT 0,
	selling_price DOUBLE PRECISION NOT NULL DEFAULT 0,
	stock_qty INTEGER NOT NULL DEFAULT 0,
	reorder_level INTEGER NOT NULL DEFAULT 10,
	image_url TEXT,
	is_active BOOLEAN NOT NULL DEFAULT TRUE,
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_products_barcode ON products(barcode);
CREATE INDEX IF NOT EXISTS idx_products_category ON products(category_id);
CREATE INDEX IF NOT EXISTS idx_products_name ON products(name);

CREATE TABLE IF NOT EXISTS customers (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	email TEXT,
	phone TEXT,
	address TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_customers_phone ON customers(phone);

CREATE TABLE IF NOT EXISTS suppliers (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	email TEXT,
	phone TEXT,
	address TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sales (
	id TEXT PRIMARY KEY,
	cashier_id TEXT NOT NULL REFERENCES users(id),
	customer_id TEXT REFERENCES customers(id),
	subtotal DOUBLE PRECISION NOT NULL DEFAULT 0,
	discount DOUBLE PRECISION NOT NULL DEFAULT 0,
	tax DOUBLE PRECISION NOT NULL DEFAULT 0,
	total DOUBLE PRECISION NOT NULL DEFAULT 0,
	payment_method TEXT NOT NULL DEFAULT 'cash',
	status TEXT NOT NULL DEFAULT 'completed',
	note TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sales_cashier ON sales(cashier_id);
CREATE INDEX IF NOT EXISTS idx_sales_created_at ON sales(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sales_status ON sales(status);

CREATE TABLE IF NOT EXISTS sale_items (
	id TEXT PRIMARY KEY,
	sale_id TEXT NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
	product_id TEXT NOT NULL REFERENCES products(id),
	quantity INTEGER NOT NULL,
	unit_price DOUBLE PRECISION NOT NULL,
	total DOUBLE PRECISION NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sale_items_sale ON sale_items(sale_id);
CREATE INDEX IF NOT EXISTS idx_sale_items_product ON sale_items(product_id);

CREATE TABLE IF NOT EXISTS purchases (
	id TEXT PRIMARY KEY,
	supplier_id TEXT REFERENCES suppliers(id) ON DELETE SET NULL,
	user_id TEXT NOT NULL REFERENCES users(id),
	total DOUBLE PRECISION NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'received',
	note TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_purchases_created_at ON purchases(created_at DESC);

CREATE TABLE IF NOT EXISTS purchase_items (
	id TEXT PRIMARY KEY,
	purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE CASCADE,
	product_id TEXT NOT NULL REFERENCES products(id),
	quantity INTEGER NOT NULL,
	unit_price DOUBLE PRECISION NOT NULL,
	total DOUBLE PRECISION NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_purchase_items_purchase ON purchase_items(purchase_id);

CREATE TABLE IF NOT EXISTS stock_adjustments (
	id TEXT PRIMARY KEY,
	product_id TEXT NOT NULL REFERENCES products(id),
	user_id TEXT NOT NULL REFERENCES users(id),
	quantity INTEGER NOT NULL,
	reason TEXT NOT NULL,
	created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_stock_adj_product ON stock_adjustments(product_id);
CREATE INDEX IF NOT EXISTS idx_stock_adj_created_at ON stock_adjustments(created_at DESC);

CREATE TABLE IF NOT EXISTS shifts (
	id UUID PRIMARY KEY,
	cashier_id UUID NOT NULL,
	opening_float DOUBLE PRECISION NOT NULL DEFAULT 0,
	opening_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	closing_time TIMESTAMPTZ,
	cash_sales DOUBLE PRECISION NOT NULL DEFAULT 0,
	mpesa_sales DOUBLE PRECISION NOT NULL DEFAULT 0,
	card_sales DOUBLE PRECISION NOT NULL DEFAULT 0,
	other_sales DOUBLE PRECISION NOT NULL DEFAULT 0,
	total_sales DOUBLE PRECISION NOT NULL DEFAULT 0,
	transaction_count INTEGER NOT NULL DEFAULT 0,
	closing_float DOUBLE PRECISION,
	expected_cash DOUBLE PRECISION,
	actual_cash DOUBLE PRECISION,
	variance DOUBLE PRECISION,
	status TEXT NOT NULL DEFAULT 'open',
	notes TEXT,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shifts_cashier ON shifts(cashier_id);
CREATE INDEX IF NOT EXISTS idx_shifts_status ON shifts(status);
CREATE INDEX IF NOT EXISTS idx_shifts_created_at ON shifts(created_at DESC);
`

const schemaShops = `
CREATE TABLE IF NOT EXISTS shops (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	business_type TEXT NOT NULL DEFAULT 'retail',
	email TEXT DEFAULT '',
	phone TEXT DEFAULT '',
	address TEXT DEFAULT '',
	country TEXT NOT NULL DEFAULT '',
	county TEXT NOT NULL DEFAULT '',
	town TEXT NOT NULL DEFAULT '',
	currency TEXT NOT NULL DEFAULT 'KES',
	timezone TEXT NOT NULL DEFAULT 'Africa/Nairobi',
	logo TEXT DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	last_activity_at TIMESTAMPTZ,
	suspended_at TIMESTAMPTZ,
	suspension_reason TEXT NOT NULL DEFAULT '',
	suspended_by TEXT,
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS last_activity_at TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS suspension_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS suspended_by TEXT;
CREATE INDEX IF NOT EXISTS idx_shops_status_activity ON shops(status, last_activity_at DESC);
`

const schemaShopSettings = `
CREATE TABLE IF NOT EXISTS shop_settings (
	id TEXT PRIMARY KEY,
	shop_id TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
	tax_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
	receipt_footer TEXT DEFAULT 'Thank you for your business!',
	invoice_prefix TEXT DEFAULT 'INV-',
	default_payment_method TEXT DEFAULT 'cash',
	low_stock_threshold INTEGER NOT NULL DEFAULT 10,
	enable_notifications BOOLEAN NOT NULL DEFAULT TRUE,
	currency TEXT NOT NULL DEFAULT 'KES',
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shop_settings_shop ON shop_settings(shop_id);
`

const schemaUsersV2 = `
ALTER TABLE users ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE users ADD COLUMN IF NOT EXISTS username TEXT DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone TEXT DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
CREATE INDEX IF NOT EXISTS idx_users_shop ON users(shop_id);
`

const schemaSuperAdmin = `
CREATE TABLE IF NOT EXISTS shop_status_audit (
	id TEXT PRIMARY KEY,
	shop_id TEXT NOT NULL REFERENCES shops(id),
	actor_user_id TEXT NOT NULL,
	action TEXT NOT NULL CHECK (action IN ('suspended', 'restored')),
	reason TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_shop_status_audit_shop_created
	ON shop_status_audit(shop_id, created_at DESC);
CREATE TABLE IF NOT EXISTS user_status_audit (
	id TEXT PRIMARY KEY,
	shop_id TEXT NOT NULL REFERENCES shops(id),
	target_user_id TEXT NOT NULL,
	actor_user_id TEXT NOT NULL,
	action TEXT NOT NULL CHECK (action IN ('suspended', 'restored')),
	reason TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_user_status_audit_shop_created
	ON user_status_audit(shop_id, created_at DESC);
`

const schemaTenantIsolation = `
ALTER TABLE categories ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE products ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE customers ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE suppliers ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE sales ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE sale_items ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE purchase_items ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE stock_adjustments ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS shop_id TEXT REFERENCES shops(id);

CREATE INDEX IF NOT EXISTS idx_categories_shop ON categories(shop_id);
CREATE INDEX IF NOT EXISTS idx_products_shop ON products(shop_id);
CREATE INDEX IF NOT EXISTS idx_customers_shop ON customers(shop_id);
CREATE INDEX IF NOT EXISTS idx_suppliers_shop ON suppliers(shop_id);
CREATE INDEX IF NOT EXISTS idx_sales_shop ON sales(shop_id);
CREATE INDEX IF NOT EXISTS idx_sale_items_shop ON sale_items(shop_id);
CREATE INDEX IF NOT EXISTS idx_purchases_shop ON purchases(shop_id);
CREATE INDEX IF NOT EXISTS idx_purchase_items_shop ON purchase_items(shop_id);
CREATE INDEX IF NOT EXISTS idx_stock_adjustments_shop ON stock_adjustments(shop_id);
CREATE INDEX IF NOT EXISTS idx_shifts_shop ON shifts(shop_id);
`

const schemaMpesa = `
CREATE TABLE IF NOT EXISTS mpesa_transactions (
	id                  TEXT PRIMARY KEY,
	shop_id             TEXT REFERENCES shops(id),
	merchant_request_id TEXT,
	checkout_request_id TEXT UNIQUE NOT NULL,
	phone               TEXT NOT NULL,
	amount              DOUBLE PRECISION NOT NULL,
	account_reference   TEXT,
	status              TEXT NOT NULL DEFAULT 'pending',
	mpesa_receipt       TEXT,
	result_code         TEXT,
	result_desc         TEXT,
	created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mpesa_checkout ON mpesa_transactions(checkout_request_id);
CREATE INDEX IF NOT EXISTS idx_mpesa_shop    ON mpesa_transactions(shop_id);
`
