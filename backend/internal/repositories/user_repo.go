package repositories

import (
	"database/sql"
	"fmt"
	"pos/internal/models"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type UserRepo struct {
	db *sqlx.DB
}

func NewUserRepo(db *sqlx.DB) *UserRepo {
	return &UserRepo{db: db}
}

// FindByEmail is global (used during login pre-shop context).
func (r *UserRepo) FindByEmail(email string) (*models.User, error) {
	user := &models.User{}
	err := r.db.Get(user, `SELECT u.*, COALESCE(s.status, '') AS shop_status FROM users u LEFT JOIN shops s ON s.id = u.shop_id WHERE u.email = $1`, email)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// FindByUsername is global (used during registration pre-shop context).
func (r *UserRepo) FindByUsername(username string) (*models.User, error) {
	user := &models.User{}
	err := r.db.Get(user, `SELECT * FROM users WHERE username = $1 AND is_active = TRUE`, username)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// FindByPhone is global (used during registration pre-shop context).
func (r *UserRepo) FindByPhone(phone string) (*models.User, error) {
	user := &models.User{}
	err := r.db.Get(user, `SELECT * FROM users WHERE phone = $1 AND is_active = TRUE`, phone)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// FindByID is shop-scoped. A user can only look up another user in the same shop.
func (r *UserRepo) FindByID(shopID, id string) (*models.User, error) {
	user := &models.User{}
	err := r.db.Get(user, `SELECT * FROM users WHERE id = $1 AND shop_id = $2`, id, shopID)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// FindAuthByID is used after validating a token so the API always returns the current user role.
func (r *UserRepo) FindAuthByID(id string) (*models.User, error) {
	user := &models.User{}
	err := r.db.Get(user, `SELECT * FROM users WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *UserRepo) RecordLogin(userID, shopID string) error {
	_, err := r.db.Exec(`UPDATE users SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1`, userID)
	if err != nil || shopID == "" {
		return err
	}
	_, err = r.db.Exec(`UPDATE shops SET last_activity_at = NOW() WHERE id = $1`, shopID)
	return err
}

func (r *UserRepo) UpdatePasswordByID(userID, passwordHash string) error {
	result, err := r.db.Exec(`UPDATE users SET password = $1, updated_at = NOW() WHERE id = $2 AND is_active = TRUE`, passwordHash, userID)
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

func (r *UserRepo) ListForSuperAdmin(shopID string) ([]models.User, error) {
	users := []models.User{}
	err := r.db.Select(&users, `SELECT * FROM users WHERE shop_id = $1 ORDER BY created_at ASC`, shopID)
	return users, err
}

func (r *UserRepo) ListStatusAudit(shopID string) ([]models.UserStatusChange, error) {
	changes := []models.UserStatusChange{}
	err := r.db.Select(&changes, `
		SELECT a.id, a.shop_id, a.target_user_id AS user_id, target.name AS user_name,
			target.email AS user_email, a.action, a.reason, actor.name AS actor_name, a.created_at
		FROM user_status_audit a
		JOIN users target ON target.id::text = a.target_user_id
		JOIN users actor ON actor.id::text = a.actor_user_id
		WHERE a.shop_id = $1
		ORDER BY a.created_at DESC LIMIT 100`, shopID)
	return changes, err
}

func (r *UserRepo) SetStatus(shopID, userID, actorID string, active bool, reason string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var current bool
	var role string
	if err := tx.QueryRowx(`SELECT is_active, role FROM users WHERE id = $1 AND shop_id = $2 FOR UPDATE`, userID, shopID).Scan(&current, &role); err != nil {
		return err
	}
	if role == string(models.RoleSuperAdmin) {
		return fmt.Errorf("platform administrator status cannot be changed here")
	}
	if current == active {
		return tx.Commit()
	}
	if _, err := tx.Exec(`UPDATE users SET is_active = $1, updated_at = NOW() WHERE id = $2 AND shop_id = $3`, active, userID, shopID); err != nil {
		return err
	}
	action := "suspended"
	if active {
		action = "restored"
		reason = "User account restored by super admin"
	}
	if _, err := tx.Exec(`INSERT INTO user_status_audit (id, shop_id, target_user_id, actor_user_id, action, reason) VALUES ($1, $2, $3, $4, $5, $6)`, uuid.New().String(), shopID, userID, actorID, action, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// List is shop-scoped.
func (r *UserRepo) List(shopID string) ([]models.User, error) {
	var users []models.User
	err := r.db.Select(&users, `SELECT * FROM users WHERE shop_id = $1 ORDER BY created_at DESC`, shopID)
	return users, err
}

// Create is shop-scoped. shopID is set on the user record.
func (r *UserRepo) Create(shopID string, u *models.User) error {
	if shopID == "" {
		return fmt.Errorf("shop ID is required")
	}

	u.ID = uuid.New().String()
	var shopNull sql.NullString
	err := r.db.QueryRowx(
		`INSERT INTO users (id, shop_id, name, username, email, phone, password, role, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, shop_id, is_active, created_at, updated_at`,
		u.ID, shopID, u.Name, u.Username, u.Email, u.Phone, u.Password, u.Role, true,
	).Scan(&u.ID, &shopNull, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	u.ShopID = shopNull
	return err
}

// Update is shop-scoped. Only users in the same shop can be updated.
func (r *UserRepo) Update(shopID, id string, fields map[string]interface{}) error {
	fields["id"] = id
	fields["shop_id"] = shopID
	_, err := r.db.NamedExec(
		`UPDATE users SET
			name = COALESCE(:name, name),
			email = COALESCE(:email, email),
			password = COALESCE(NULLIF(:password, ''), password),
			role = COALESCE(NULLIF(:role, ''), role),
			is_active = COALESCE(:is_active, is_active),
			updated_at = NOW()
		WHERE id = :id AND shop_id = :shop_id`,
		fields,
	)
	return err
}

// Delete is shop-scoped. Only users in the same shop can be deactivated.
func (r *UserRepo) Delete(shopID, id string) error {
	_, err := r.db.Exec(`UPDATE users SET is_active = FALSE, updated_at = NOW() WHERE id = $1 AND shop_id = $2`, id, shopID)
	return err
}

// ExistsInShop checks if a user (identified by ID) belongs to a shop.
func (r *UserRepo) ExistsInShop(shopID, userID string) (bool, error) {
	var count int
	err := r.db.Get(&count, `SELECT COUNT(*) FROM users WHERE id = $1 AND shop_id = $2 AND is_active = TRUE`, userID, shopID)
	if err != nil {
		return false, fmt.Errorf("check user shop: %w", err)
	}
	return count > 0, nil
}
