package middleware

import (
	"database/sql"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jmoiron/sqlx"
)

type Claims struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	ShopID string `json:"shop_id"`
	jwt.RegisteredClaims
}

func Auth(db *sqlx.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "error": "unauthorized"})
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, fiber.ErrUnauthorized
			}
			return []byte(os.Getenv("JWT_SECRET")), nil
		})
		if err != nil || !token.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "error": "invalid token"})
		}

		var user struct {
			Role     string         `db:"role"`
			IsActive bool           `db:"is_active"`
			ShopID   sql.NullString `db:"shop_id"`
		}
		if err := db.Get(&user, `SELECT role, is_active, shop_id FROM users WHERE id = $1`, claims.UserID); err != nil {
			if err == sql.ErrNoRows {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "error": "Your session is no longer valid. Please sign in again."})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "error": "Unable to verify your account. Please try again."})
		}
		if !user.IsActive {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "code": "account_inactive", "error": "This account has been suspended. Contact your shop administrator."})
		}

		shopID := ""
		if user.ShopID.Valid {
			shopID = user.ShopID.String
		}
		if user.Role == "super_admin" {
			shopID = ""
		} else {
			if shopID == "" {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"success": false, "error": "This account is not linked to a shop."})
			}
			var status string
			if err := db.Get(&status, `SELECT status FROM shops WHERE id = $1`, shopID); err != nil {
				if err == sql.ErrNoRows {
					return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"success": false, "error": "This account is not linked to an active shop."})
				}
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "error": "Unable to verify shop access. Please try again."})
			}
			if status != "active" {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"success": false, "code": "shop_suspended", "error": "This shop is suspended. Contact support for assistance."})
			}
			// One write at most every five minutes per shop keeps the activity list current without logging every request.
			_, _ = db.Exec(`UPDATE shops SET last_activity_at = NOW() WHERE id = $1 AND (last_activity_at IS NULL OR last_activity_at < NOW() - INTERVAL '5 minutes')`, shopID)
		}

		c.Locals("userID", claims.UserID)
		c.Locals("role", user.Role)
		c.Locals("shopID", shopID)
		return c.Next()
	}
}

func RequireRole(roles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, _ := c.Locals("role").(string)
		for _, r := range roles {
			if r == role {
				return c.Next()
			}
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"success": false, "error": "forbidden"})
	}
}

// RequireShop rejects requests from users who do not belong to a shop.
// This prevents users without a shop_id (e.g. legacy seed admin) from accessing
// shop-scoped resources.
func RequireShop() fiber.Handler {
	return func(c *fiber.Ctx) error {
		shopID, _ := c.Locals("shopID").(string)
		if shopID == "" {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"success": false, "error": "no shop assigned"})
		}
		return c.Next()
	}
}
