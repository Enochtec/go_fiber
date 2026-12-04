package models

import "database/sql"

type Role string

const (
	RoleAdmin      Role = "admin"
	RoleManager    Role = "manager"
	RoleCashier    Role = "cashier"
	RoleSuperAdmin Role = "super_admin"
)

type User struct {
	ID          string         `db:"id" json:"id"`
	ShopID      sql.NullString `db:"shop_id" json:"shop_id"`
	Name        string         `db:"name" json:"name"`
	Username    string         `db:"username" json:"username"`
	Email       string         `db:"email" json:"email"`
	Phone       string         `db:"phone" json:"phone"`
	Password    string         `db:"password" json:"-"`
	Role        Role           `db:"role" json:"role"`
	IsActive    bool           `db:"is_active" json:"is_active"`
	CreatedAt   Time           `db:"created_at" json:"created_at"`
	UpdatedAt   Time           `db:"updated_at" json:"updated_at"`
	LastLoginAt *Time          `db:"last_login_at" json:"last_login_at"`
	ShopStatus  string         `db:"shop_status" json:"-"`
}

type UserStatusChange struct {
	ID        string `db:"id" json:"id"`
	ShopID    string `db:"shop_id" json:"shop_id"`
	UserID    string `db:"user_id" json:"user_id"`
	UserName  string `db:"user_name" json:"user_name"`
	UserEmail string `db:"user_email" json:"user_email"`
	Action    string `db:"action" json:"action"`
	Reason    string `db:"reason" json:"reason"`
	ActorName string `db:"actor_name" json:"actor_name"`
	CreatedAt Time   `db:"created_at" json:"created_at"`
}

type CreateUserInput struct {
	Name     string `json:"name" validate:"required,min=2,max=100"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6"`
	Role     Role   `json:"role" validate:"required,oneof=admin manager cashier"`
}

type UpdateUserInput struct {
	Name     string `json:"name" validate:"omitempty,min=2,max=100"`
	Email    string `json:"email" validate:"omitempty,email"`
	Password string `json:"password" validate:"omitempty,min=6"`
	Role     Role   `json:"role" validate:"omitempty,oneof=admin manager cashier"`
	IsActive *bool  `json:"is_active"`
}

type LoginInput struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type ChangePasswordInput struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8"`
	ConfirmPassword string `json:"confirm_password" validate:"required,eqfield=NewPassword"`
}
