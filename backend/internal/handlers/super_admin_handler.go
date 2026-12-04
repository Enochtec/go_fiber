package handlers

import (
	"database/sql"
	"errors"
	"pos/internal/models"
	"pos/internal/repositories"
	"pos/internal/utils"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
)

type SuperAdminHandler struct {
	shops    *repositories.ShopRepo
	users    *repositories.UserRepo
	validate *validator.Validate
}

func NewSuperAdminHandler(shops *repositories.ShopRepo, users *repositories.UserRepo, validate *validator.Validate) *SuperAdminHandler {
	return &SuperAdminHandler{shops: shops, users: users, validate: validate}
}

func (h *SuperAdminHandler) ListShops(c *fiber.Ctx) error {
	shops, err := h.shops.ListForAdmin()
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.OK(c, shops)
}

func (h *SuperAdminHandler) Audit(c *fiber.Ctx) error {
	changes, err := h.shops.ListStatusAudit(c.Params("id"))
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.OK(c, changes)
}

func (h *SuperAdminHandler) ListUsers(c *fiber.Ctx) error {
	users, err := h.users.ListForSuperAdmin(c.Params("id"))
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.OK(c, users)
}

func (h *SuperAdminHandler) UserAudit(c *fiber.Ctx) error {
	changes, err := h.users.ListStatusAudit(c.Params("id"))
	if err != nil {
		return utils.Internal(c, err)
	}
	return utils.OK(c, changes)
}

func (h *SuperAdminHandler) Suspend(c *fiber.Ctx) error {
	var input models.ShopSuspensionInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "Please provide a suspension reason.")
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, "Please enter a reason of at least 3 characters (maximum 500).")
	}
	return h.setStatus(c, "suspended", input.Reason)
}

func (h *SuperAdminHandler) Restore(c *fiber.Ctx) error {
	return h.setStatus(c, "active", "")
}

func (h *SuperAdminHandler) SuspendUser(c *fiber.Ctx) error {
	input, err := h.userReason(c)
	if err != nil {
		return err
	}
	return h.setUserStatus(c, false, input.Reason)
}

func (h *SuperAdminHandler) RestoreUser(c *fiber.Ctx) error {
	return h.setUserStatus(c, true, "")
}

func (h *SuperAdminHandler) userReason(c *fiber.Ctx) (*models.ShopSuspensionInput, error) {
	var input models.ShopSuspensionInput
	if err := c.BodyParser(&input); err != nil {
		return nil, utils.BadRequest(c, "Please provide a suspension reason.")
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err := h.validate.Struct(input); err != nil {
		return nil, utils.BadRequest(c, "Please enter a reason of at least 3 characters (maximum 500).")
	}
	return &input, nil
}

func (h *SuperAdminHandler) setUserStatus(c *fiber.Ctx, active bool, reason string) error {
	if err := h.users.SetStatus(c.Params("id"), c.Params("userID"), c.Locals("userID").(string), active, reason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "user")
		}
		return utils.Internal(c, err)
	}
	user, err := h.users.FindByID(c.Params("id"), c.Params("userID"))
	if err != nil {
		return utils.NotFound(c, "user")
	}
	return utils.OK(c, user)
}

func (h *SuperAdminHandler) setStatus(c *fiber.Ctx, status, reason string) error {
	if err := h.shops.UpdateStatus(c.Params("id"), c.Locals("userID").(string), status, reason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return utils.NotFound(c, "shop")
		}
		return utils.Internal(c, err)
	}
	shop, err := h.shops.FindByID(c.Params("id"))
	if err != nil {
		return utils.NotFound(c, "shop")
	}
	return utils.OK(c, shop)
}
