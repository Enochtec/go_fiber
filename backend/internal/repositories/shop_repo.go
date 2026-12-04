package repositories

import (
	"fmt"
	"pos/internal/models"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type ShopRepo struct {
	db *sqlx.DB
}

func NewShopRepo(db *sqlx.DB) *ShopRepo {
	return &ShopRepo{db: db}
}

func (r *ShopRepo) Create(shop *models.Shop) error {
	shop.ID = uuid.New().String()
	return r.db.QueryRowx(`
		INSERT INTO shops (id, name, business_type, email, phone, address, country, county, town, currency, timezone, logo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, created_at, updated_at`,
		shop.ID, shop.Name, shop.BusinessType, shop.Email, shop.Phone,
		shop.Address, shop.Country, shop.County, shop.Town,
		shop.Currency, shop.Timezone, shop.Logo,
	).Scan(&shop.ID, &shop.CreatedAt, &shop.UpdatedAt)
}

func (r *ShopRepo) FindByID(id string) (*models.Shop, error) {
	shop := &models.Shop{}
	err := r.db.Get(shop, `SELECT * FROM shops WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	return shop, nil
}

func (r *ShopRepo) UpdateName(id, name string) error {
	_, err := r.db.Exec(`UPDATE shops SET name = $1, updated_at = NOW() WHERE id = $2`, name, id)
	return err
}

func (r *ShopRepo) FindByEmail(email string) (*models.Shop, error) {
	shop := &models.Shop{}
	err := r.db.Get(shop, `SELECT * FROM shops WHERE email = $1`, email)
	if err != nil {
		return nil, err
	}
	return shop, nil
}

func (r *ShopRepo) CreateSettings(s *models.ShopSettings) error {
	s.ID = uuid.New().String()
	return r.db.QueryRowx(`
		INSERT INTO shop_settings (id, shop_id, tax_rate, receipt_footer, invoice_prefix, default_payment_method, low_stock_threshold, enable_notifications, currency)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`,
		s.ID, s.ShopID, s.TaxRate, s.ReceiptFooter, s.InvoicePrefix,
		s.DefaultPaymentMethod, s.LowStockThreshold, s.EnableNotifications, s.Currency,
	).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
}

func (r *ShopRepo) FindSettingsByShopID(shopID string) (*models.ShopSettings, error) {
	s := &models.ShopSettings{}
	err := r.db.Get(s, `SELECT * FROM shop_settings WHERE shop_id = $1`, shopID)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *ShopRepo) ListForAdmin() ([]models.AdminShop, error) {
	shops := []models.AdminShop{}
	err := r.db.Select(&shops, `
		SELECT s.*,
			COALESCE(owner.name, '') AS owner_name,
			COALESCE(owner.email, '') AS owner_email,
			COALESCE(owner.is_active, FALSE) AS owner_active,
			(SELECT COUNT(*)::int FROM users u WHERE u.shop_id = s.id) AS user_count,
			(SELECT COUNT(*)::int FROM sales sa WHERE sa.shop_id = s.id) AS sales_count,
			(SELECT MAX(sa.created_at) FROM sales sa WHERE sa.shop_id = s.id) AS last_sale_at
		FROM shops s
		LEFT JOIN LATERAL (
			SELECT name, email, is_active FROM users
			WHERE shop_id = s.id AND role = 'admin'
			ORDER BY created_at ASC LIMIT 1
		) owner ON TRUE
		ORDER BY s.created_at DESC`)
	return shops, err
}

func (r *ShopRepo) ListStatusAudit(shopID string) ([]models.ShopStatusChange, error) {
	changes := []models.ShopStatusChange{}
	err := r.db.Select(&changes, `
		SELECT a.id, a.shop_id, s.name AS shop_name, a.action, a.reason,
			u.name AS actor_name, u.email AS actor_email, a.created_at
		FROM shop_status_audit a
		JOIN shops s ON s.id = a.shop_id
		JOIN users u ON u.id::text = a.actor_user_id
		WHERE a.shop_id = $1
		ORDER BY a.created_at DESC LIMIT 100`, shopID)
	return changes, err
}

func (r *ShopRepo) UpdateStatus(shopID, actorID, status, reason string) error {
	if status != "active" && status != "suspended" {
		return fmt.Errorf("invalid shop status")
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var current string
	if err := tx.Get(&current, `SELECT status FROM shops WHERE id = $1 FOR UPDATE`, shopID); err != nil {
		return err
	}
	if current == status {
		return tx.Commit()
	}

	if status == "suspended" {
		_, err = tx.Exec(`UPDATE shops SET status = 'suspended', suspended_at = NOW(), suspension_reason = $1, suspended_by = $2, updated_at = NOW() WHERE id = $3`, reason, actorID, shopID)
	} else {
		_, err = tx.Exec(`UPDATE shops SET status = 'active', suspended_at = NULL, suspension_reason = '', suspended_by = NULL, updated_at = NOW() WHERE id = $1`, shopID)
	}
	if err != nil {
		return err
	}
	auditReason := reason
	if status == "active" {
		auditReason = "Shop restored by super admin"
	}
	action := "suspended"
	if status == "active" {
		action = "restored"
	}
	_, err = tx.Exec(`INSERT INTO shop_status_audit (id, shop_id, actor_user_id, action, reason) VALUES ($1, $2, $3, $4, $5)`, uuid.New().String(), shopID, actorID, action, auditReason)
	if err != nil {
		return err
	}
	return tx.Commit()
}
