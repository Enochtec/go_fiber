package repositories

import (
	"pos/internal/models"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type InventoryRepo struct {
	db *sqlx.DB
}

func NewInventoryRepo(db *sqlx.DB) *InventoryRepo {
	return &InventoryRepo{db: db}
}

func (r *InventoryRepo) ListAdjustments(shopID string, page, limit int) ([]models.StockAdjustment, int, error) {
	var total int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM stock_adjustments WHERE shop_id = $1`, shopID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	var adjs []models.StockAdjustment
	err = r.db.Select(&adjs, `
		SELECT sa.*, p.name AS product_name, u.name AS user_name
		FROM stock_adjustments sa
		JOIN products p ON sa.product_id = p.id
		JOIN users u ON sa.user_id = u.id
		WHERE sa.shop_id = $1
		ORDER BY sa.created_at DESC
		LIMIT $2 OFFSET $3`, shopID, limit, offset)
	return adjs, total, err
}

func (r *InventoryRepo) CreateAdjustment(tx *sqlx.Tx, shopID string, adj *models.StockAdjustment) error {
	adj.ID = uuid.New().String()
	return tx.QueryRowx(`
		INSERT INTO stock_adjustments (id, product_id, user_id, quantity, reason, shop_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
		adj.ID, adj.ProductID, adj.UserID, adj.Quantity, adj.Reason, shopID,
	).Scan(&adj.ID, &adj.CreatedAt)
}

func (r *InventoryRepo) GetDashboardStats(shopID string) (*models.DashboardStats, error) {
	stats := &models.DashboardStats{}
	err := r.db.Get(stats, `
		WITH sales_stats AS (
			SELECT
				COALESCE(SUM(total) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day'), 0) AS today_sales,
				COUNT(*) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day') AS today_orders,
				COALESCE(AVG(total) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day'), 0) AS today_avg_sale,
				COALESCE(SUM(total) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day' AND payment_method='cash'), 0) AS today_cash_sales,
				COALESCE(SUM(total) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day' AND payment_method='mpesa'), 0) AS today_mpesa,
				COALESCE(SUM(total) FILTER (WHERE created_at >= CURRENT_DATE AND created_at < CURRENT_DATE + INTERVAL '1 day' AND payment_method='card'), 0) AS today_card,
				COALESCE(SUM(total) FILTER (WHERE created_at >= date_trunc('month', CURRENT_DATE)), 0) AS month_sales,
				COALESCE(SUM(total) FILTER (WHERE created_at >= CURRENT_DATE - INTERVAL '1 day' AND created_at < CURRENT_DATE), 0) AS yesterday_sales
			FROM sales
			WHERE status = 'completed' AND shop_id = $1
				AND created_at >= LEAST(CURRENT_DATE - INTERVAL '1 day', date_trunc('month', CURRENT_DATE))
				AND created_at < CURRENT_DATE + INTERVAL '1 day'
		), product_stats AS (
			SELECT
				COUNT(*) AS total_products,
				COUNT(*) FILTER (WHERE stock_qty > 0 AND stock_qty <= reorder_level) AS low_stock_count,
				COUNT(*) FILTER (WHERE stock_qty = 0) AS out_of_stock
			FROM products WHERE is_active = TRUE AND shop_id = $1
		)
		SELECT sales_stats.*, product_stats.*,
			(SELECT COUNT(*) FROM customers WHERE shop_id = $1) AS total_customers
		FROM sales_stats CROSS JOIN product_stats
	`, shopID)
	return stats, err
}

func (r *InventoryRepo) DB() *sqlx.DB {
	return r.db
}
