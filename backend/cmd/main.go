package main

import (
	"log"
	"os"
	"path/filepath"
	"pos/internal/database"
	"pos/internal/handlers"
	"pos/internal/repositories"
	"pos/internal/routes"
	"pos/internal/services"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	db, err := database.Connect()
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	defer db.Close()

	validate := validator.New()

	userRepo := repositories.NewUserRepo(db)
	productRepo := repositories.NewProductRepo(db)
	saleRepo := repositories.NewSaleRepo(db)
	customerRepo := repositories.NewCustomerRepo(db)
	supplierRepo := repositories.NewSupplierRepo(db)
	purchaseRepo := repositories.NewPurchaseRepo(db)
	inventoryRepo := repositories.NewInventoryRepo(db)
	shiftRepo := repositories.NewShiftRepo(db)
	shopRepo := repositories.NewShopRepo(db)

	authSvc := services.NewAuthService(userRepo)
	saleSvc := services.NewSaleService(saleRepo, productRepo)
	purchaseSvc := services.NewPurchaseService(purchaseRepo, productRepo)
	inventorySvc := services.NewInventoryService(inventoryRepo, productRepo)
	reportSvc := services.NewReportService(db)
	registrationSvc := services.NewRegistrationService(db, shopRepo, userRepo, authSvc)
	uploadHandler := handlers.NewUploadHandler()
	mpesaSvc := services.NewMpesaService()
	emailSvc := services.NewEmailService()

	h := &routes.Handlers{
		Auth:       handlers.NewAuthHandler(authSvc, userRepo, validate),
		User:       handlers.NewUserHandler(userRepo, authSvc, validate),
		Product:    handlers.NewProductHandler(productRepo, validate),
		Sale:       handlers.NewSaleHandler(saleRepo, saleSvc, validate),
		Customer:   handlers.NewCustomerHandler(customerRepo, validate),
		Supplier:   handlers.NewSupplierHandler(supplierRepo, validate),
		Purchase:   handlers.NewPurchaseHandler(purchaseRepo, purchaseSvc, validate),
		Inventory:  handlers.NewInventoryHandler(inventoryRepo, inventorySvc, validate),
		Report:     handlers.NewReportHandler(reportSvc),
		Shift:      handlers.NewShiftHandler(shiftRepo, validate),
		Register:   handlers.NewRegisterHandler(registrationSvc, validate),
		Upload:     uploadHandler,
		Shop:       handlers.NewShopHandler(shopRepo, validate),
		Mpesa:      handlers.NewMpesaHandler(db, mpesaSvc),
		Email:      handlers.NewEmailHandler(saleRepo, shopRepo, emailSvc),
		SuperAdmin: handlers.NewSuperAdminHandler(shopRepo, userRepo, validate),
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			return c.Status(code).JSON(fiber.Map{"success": false, "error": err.Error()})
		},
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
		AllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
	}))

	app.Use(func(c *fiber.Ctx) error {
		if err := c.Next(); err != nil {
			return err
		}
		path := c.Path()
		if strings.HasPrefix(path, "/_app/") || strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".png") || strings.HasSuffix(path, ".svg") || strings.HasSuffix(path, ".ico") || strings.HasSuffix(path, ".woff2") {
			c.Response().Header.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		return nil
	})

	routes.Setup(app, h, db)

	app.Static("/uploads", filepath.Join(".", "uploads"))

	webDir := filepath.Join(".", "web")
	app.Get("/*", func(c *fiber.Ctx) error {
		if strings.HasPrefix(c.Path(), "/api") {
			return c.Status(404).JSON(fiber.Map{"success": false, "error": "Not found"})
		}
		if _, err := os.Stat(webDir); err != nil {
			return c.SendStatus(404)
		}
		p := c.Path()
		if p == "/" {
			p = "/index.html"
		}
		file := filepath.Join(webDir, filepath.Clean("/"+p))
		if fi, err := os.Stat(file); err == nil && !fi.IsDir() {
			return c.SendFile(file)
		}
		if fi, err := os.Stat(file + ".html"); err == nil && !fi.IsDir() {
			return c.SendFile(file + ".html")
		}
		return c.SendFile(filepath.Join(webDir, "index.html"))
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on :%s", port)
	if err := app.Listen(":" + port); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
