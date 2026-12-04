package main

import (
	"fmt"
	"log"
	"net/mail"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"pos/internal/database"
)

func main() {
	_ = godotenv.Load()
	name := strings.TrimSpace(os.Getenv("SUPER_ADMIN_NAME"))
	email := strings.ToLower(strings.TrimSpace(os.Getenv("SUPER_ADMIN_EMAIL")))
	password := os.Getenv("SUPER_ADMIN_PASSWORD")
	if name == "" || len(name) > 100 || password == "" || len(password) < 12 {
		log.Fatal("Set SUPER_ADMIN_NAME, SUPER_ADMIN_EMAIL, and a SUPER_ADMIN_PASSWORD of at least 12 characters.")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		log.Fatal("SUPER_ADMIN_EMAIL must be a valid email address.")
	}

	db, err := database.Connect()
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	defer db.Close()

	var existing int
	if err := db.Get(&existing, `SELECT COUNT(*) FROM users WHERE email = $1`, email); err != nil {
		log.Fatalf("Unable to check existing account: %v", err)
	}
	if existing != 0 {
		log.Fatal("An account already uses this email. No account was changed.")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("Unable to secure password: %v", err)
	}
	_, err = db.Exec(`INSERT INTO users (id, shop_id, name, username, email, phone, password, role, is_active)
		VALUES ($1, NULL, $2, '', $3, '', $4, 'super_admin', TRUE)`, uuid.New().String(), name, email, string(hash))
	if err != nil {
		log.Fatalf("Unable to create super admin: %v", err)
	}
	fmt.Printf("Super admin account created for %s. Remove SUPER_ADMIN_PASSWORD from the environment now.\n", email)
}
