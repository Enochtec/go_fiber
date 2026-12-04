package handlers

import (
	"database/sql"
	"errors"
	"log"
	"pos/internal/models"
	"pos/internal/repositories"
	"pos/internal/utils"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

type ProductHandler struct {
	products *repositories.ProductRepo
	validate *validator.Validate
}

func NewProductHandler(products *repositories.ProductRepo, v *validator.Validate) *ProductHandler {
	return &ProductHandler{products: products, validate: v}
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	normalized := strings.TrimSpace(*value)
	if normalized == "" {
		return nil
	}
	return &normalized
}

func productWriteError(c *fiber.Ctx, operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			message := "a product identifier already exists in this shop"
			switch pgErr.ConstraintName {
			case "idx_products_shop_barcode_unique", "products_barcode_key":
				message = "a product with this barcode already exists in this shop"
			case "idx_products_shop_sku_unique", "products_sku_key":
				message = "a product with this SKU already exists in this shop"
			}
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "error": message})
		}
		if pgErr.Code == "23503" {
			return utils.BadRequest(c, "the selected category is no longer available in this shop")
		}
	}
	log.Printf("[products] %s failed: %v", operation, err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
		"success": false,
		"error":   "Could not save this " + operation + ". Please try again or contact support.",
	})
}

func (h *ProductHandler) List(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	filter := models.ProductFilter{
		Search:     c.Query("search"),
		CategoryID: c.Query("category_id"),
		LowStock:   c.Query("low_stock") == "true",
		Page:       page,
		Limit:      limit,
	}

	products, total, err := h.products.List(shopID, filter)
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.Paginated(c, products, total, page, limit)
}

func (h *ProductHandler) GetByID(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	product, err := h.products.FindByID(shopID, c.Params("id"))
	if err != nil {
		return utils.NotFound(c, "product")
	}
	return utils.OK(c, product)
}

func (h *ProductHandler) GetByBarcode(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	product, err := h.products.FindByBarcode(shopID, c.Params("barcode"))
	if err != nil {
		return utils.NotFound(c, "product")
	}
	return utils.OK(c, product)
}

func (h *ProductHandler) Create(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	var input models.ProductInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "invalid request body")
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Barcode = normalizeOptionalString(input.Barcode)
	input.SKU = normalizeOptionalString(input.SKU)
	input.CategoryID = normalizeOptionalString(input.CategoryID)
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, err.Error())
	}
	if input.CategoryID != nil {
		belongs, err := h.products.CategoryBelongsToShop(shopID, *input.CategoryID)
		if err != nil {
			return utils.Internal(c, err)
		}
		if !belongs {
			return utils.BadRequest(c, "category does not belong to this shop")
		}
	}
	if exists, err := h.products.ProductNameExists(shopID, input.Name, ""); err != nil {
		return utils.Internal(c, err)
	} else if exists {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "error": "a product with this name already exists in this shop"})
	}

	product := &models.Product{
		Name:         input.Name,
		Barcode:      input.Barcode,
		SKU:          input.SKU,
		CategoryID:   input.CategoryID,
		BuyingPrice:  input.BuyingPrice,
		SellingPrice: input.SellingPrice,
		StockQty:     input.StockQty,
		ReorderLevel: input.ReorderLevel,
		ImageURL:     input.ImageURL,
		IsActive:     true,
	}

	if err := h.products.Create(shopID, product); err != nil {
		return productWriteError(c, "product", err)
	}
	return utils.Created(c, product)
}

func (h *ProductHandler) Update(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	var input models.ProductInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "invalid request body")
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Barcode = normalizeOptionalString(input.Barcode)
	input.SKU = normalizeOptionalString(input.SKU)
	input.CategoryID = normalizeOptionalString(input.CategoryID)
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, err.Error())
	}
	if input.CategoryID != nil {
		belongs, err := h.products.CategoryBelongsToShop(shopID, *input.CategoryID)
		if err != nil {
			return utils.Internal(c, err)
		}
		if !belongs {
			return utils.BadRequest(c, "category does not belong to this shop")
		}
	}
	if exists, err := h.products.ProductNameExists(shopID, input.Name, c.Params("id")); err != nil {
		return utils.Internal(c, err)
	} else if exists {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "error": "a product with this name already exists in this shop"})
	}

	if err := h.products.Update(shopID, c.Params("id"), &input); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "product")
		}
		return productWriteError(c, "product", err)
	}

	product, err := h.products.FindByID(shopID, c.Params("id"))
	if err != nil {
		return utils.NotFound(c, "product")
	}
	return utils.OK(c, product)
}

func (h *ProductHandler) Delete(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	if err := h.products.Delete(shopID, c.Params("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "product")
		}
		return utils.Internal(c, err)
	}
	return utils.OKMessage(c, "product deleted")
}

func (h *ProductHandler) ListCategories(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	cats, err := h.products.ListCategories(shopID)
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.OK(c, cats)
}

func (h *ProductHandler) CreateCategory(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	var input models.CategoryInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "invalid request body")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Description != nil {
		input.Description = normalizeOptionalString(input.Description)
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, err.Error())
	}
	if exists, err := h.products.CategoryNameExists(shopID, input.Name, ""); err != nil {
		return utils.Internal(c, err)
	} else if exists {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "error": "a category with this name already exists in this shop"})
	}

	cat := &models.Category{Name: input.Name, Description: input.Description}
	if err := h.products.CreateCategory(shopID, cat); err != nil {
		return productWriteError(c, "category", err)
	}
	return utils.Created(c, cat)
}

func (h *ProductHandler) UpdateCategory(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	var input models.CategoryInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "invalid request body")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Description != nil {
		input.Description = normalizeOptionalString(input.Description)
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, err.Error())
	}
	if exists, err := h.products.CategoryNameExists(shopID, input.Name, c.Params("id")); err != nil {
		return utils.Internal(c, err)
	} else if exists {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "error": "a category with this name already exists in this shop"})
	}
	if err := h.products.UpdateCategory(shopID, c.Params("id"), &input); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "category")
		}
		return productWriteError(c, "category", err)
	}
	return utils.OKMessage(c, "category updated")
}

func (h *ProductHandler) DeleteCategory(c *fiber.Ctx) error {
	shopID := c.Locals("shopID").(string)
	if err := h.products.DeleteCategory(shopID, c.Params("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "category")
		}
		return utils.Internal(c, err)
	}
	return utils.OKMessage(c, "category deleted")
}
