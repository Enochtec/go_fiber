package repositories

import (
	"database/sql"
	"fmt"
	"pos/internal/models"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type ProductRepo struct {
	db *sqlx.DB
}

func NewProductRepo(db *sqlx.DB) *ProductRepo {
	return &ProductRepo{db: db}
}

func (r *ProductRepo) List(shopID string, f models.ProductFilter) ([]models.Product, int, error) {
	where := []string{"p.is_active = TRUE", fmt.Sprintf("p.shop_id = $%d", 1)}
	args := []interface{}{shopID}
	i := 2

	if f.Search != "" {
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR p.barcode = $%d OR p.sku ILIKE $%d)", i, i+1, i+2))
		like := "%" + f.Search + "%"
		args = append(args, like, f.Search, like)
		i += 3
	}
	if f.CategoryID != "" {
		where = append(where, fmt.Sprintf("p.category_id = $%d", i))
		args = append(args, f.CategoryID)
		i++
	}
	if f.LowStock {
		where = append(where, "p.stock_qty <= p.reorder_level")
	}

	whereClause := strings.Join(where, " AND ")
	base := fmt.Sprintf(`FROM products p WHERE %s`, whereClause)

	var total int
	err := r.db.QueryRow("SELECT COUNT(*) "+base, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.Limit
	args = append(args, f.Limit, offset)
	query := fmt.Sprintf(`
		SELECT p.*, c.name AS category_name
		FROM products p
		LEFT JOIN categories c ON p.category_id = c.id AND c.shop_id = p.shop_id
		WHERE %s ORDER BY p.name ASC LIMIT $%d OFFSET $%d`, whereClause, i, i+1)

	var products []models.Product
	err = r.db.Select(&products, query, args...)
	return products, total, err
}

func (r *ProductRepo) FindByID(shopID, id string) (*models.Product, error) {
	p := &models.Product{}
	err := r.db.Get(p, `
		SELECT p.*, c.name AS category_name
		FROM products p
		LEFT JOIN categories c ON p.category_id = c.id AND c.shop_id = p.shop_id
		WHERE p.id = $1 AND p.shop_id = $2 AND p.is_active = TRUE`, id, shopID)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *ProductRepo) FindByBarcode(shopID, barcode string) (*models.Product, error) {
	p := &models.Product{}
	err := r.db.Get(p, `
		SELECT p.*, c.name AS category_name
		FROM products p
		LEFT JOIN categories c ON p.category_id = c.id AND c.shop_id = p.shop_id
		WHERE p.barcode = $1 AND p.shop_id = $2 AND p.is_active = TRUE`, barcode, shopID)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *ProductRepo) ProductNameExists(shopID, name, excludeID string) (bool, error) {
	var exists bool
	err := r.db.Get(&exists, `
		SELECT EXISTS(
			SELECT 1 FROM products
			WHERE shop_id = $1 AND is_active = TRUE
			  AND LOWER(TRIM(name)) = LOWER(TRIM($2))
			  AND ($3 = '' OR id::text <> $3)
		)`, shopID, name, excludeID)
	return exists, err
}

func (r *ProductRepo) CategoryNameExists(shopID, name, excludeID string) (bool, error) {
	var exists bool
	err := r.db.Get(&exists, `
		SELECT EXISTS(
			SELECT 1 FROM categories
			WHERE shop_id = $1
			  AND LOWER(TRIM(name)) = LOWER(TRIM($2))
			  AND ($3 = '' OR id::text <> $3)
		)`, shopID, name, excludeID)
	return exists, err
}

func (r *ProductRepo) CategoryBelongsToShop(shopID, categoryID string) (bool, error) {
	var exists bool
	err := r.db.Get(&exists, `
		SELECT EXISTS(
			SELECT 1 FROM categories
			WHERE id = $1 AND shop_id = $2
		)`, categoryID, shopID)
	return exists, err
}

func (r *ProductRepo) Create(shopID string, p *models.Product) error {
	p.ID = uuid.New().String()
	return r.db.QueryRowx(`
		WITH inserted AS (
			INSERT INTO products (id, shop_id, name, barcode, sku, category_id, buying_price, selling_price, stock_qty, reorder_level, image_url)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			RETURNING *
		)
		SELECT inserted.*, c.name AS category_name
		FROM inserted
		LEFT JOIN categories c ON inserted.category_id = c.id AND c.shop_id = inserted.shop_id`,
		p.ID, shopID, p.Name, p.Barcode, p.SKU, p.CategoryID, p.BuyingPrice, p.SellingPrice, p.StockQty, p.ReorderLevel, p.ImageURL,
	).StructScan(p)
}

func (r *ProductRepo) Update(shopID, id string, in *models.ProductInput) error {
	result, err := r.db.Exec(`
		UPDATE products SET
			name = $1, barcode = $2, sku = $3, category_id = $4,
			buying_price = $5, selling_price = $6, stock_qty = $7,
			reorder_level = $8, image_url = $9, updated_at = NOW()
		WHERE id = $10 AND shop_id = $11`,
		in.Name, in.Barcode, in.SKU, in.CategoryID,
		in.BuyingPrice, in.SellingPrice, in.StockQty,
		in.ReorderLevel, in.ImageURL, id, shopID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ProductRepo) Delete(shopID, id string) error {
	result, err := r.db.Exec(`UPDATE products SET is_active = FALSE, updated_at = NOW() WHERE id = $1 AND shop_id = $2 AND is_active = TRUE`, id, shopID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ProductRepo) GetStock(shopID string, tx *sqlx.Tx, productID string) (string, int, error) {
	var name string
	var stock int
	err := tx.QueryRow(`SELECT name, stock_qty FROM products WHERE id = $1 AND shop_id = $2`, productID, shopID).Scan(&name, &stock)
	return name, stock, err
}

func (r *ProductRepo) UpdateStock(tx *sqlx.Tx, productID string, delta int) error {
	_, err := tx.Exec(
		`UPDATE products SET stock_qty = stock_qty + $1, updated_at = NOW() WHERE id = $2`,
		delta, productID,
	)
	return err
}

func (r *ProductRepo) ListCategories(shopID string) ([]models.Category, error) {
	var cats []models.Category
	err := r.db.Select(&cats, `SELECT * FROM categories WHERE shop_id = $1 ORDER BY name ASC`, shopID)
	return cats, err
}

func (r *ProductRepo) CreateCategory(shopID string, c *models.Category) error {
	c.ID = uuid.New().String()
	return r.db.QueryRowx(
		`INSERT INTO categories (id, shop_id, name, description) VALUES ($1, $2, $3, $4) RETURNING id, shop_id, name, description, created_at`,
		c.ID, shopID, c.Name, c.Description,
	).StructScan(c)
}

func (r *ProductRepo) UpdateCategory(shopID, id string, in *models.CategoryInput) error {
	result, err := r.db.Exec(
		`UPDATE categories SET name = $1, description = $2 WHERE id = $3 AND shop_id = $4`,
		in.Name, in.Description, id, shopID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ProductRepo) DeleteCategory(shopID, id string) error {
	result, err := r.db.Exec(`DELETE FROM categories WHERE id = $1 AND shop_id = $2`, id, shopID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
