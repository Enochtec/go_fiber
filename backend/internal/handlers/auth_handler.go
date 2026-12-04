package handlers

import (
	"pos/internal/models"
	"pos/internal/repositories"
	"pos/internal/services"
	"pos/internal/utils"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
)

type AuthHandler struct {
	auth     *services.AuthService
	users    *repositories.UserRepo
	validate *validator.Validate
}

func NewAuthHandler(auth *services.AuthService, users *repositories.UserRepo, v *validator.Validate) *AuthHandler {
	return &AuthHandler{auth: auth, users: users, validate: v}
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var input models.LoginInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, err.Error())
	}

	user, token, err := h.auth.Login(input.Email, input.Password)
	if err != nil {
		return utils.BadRequest(c, err.Error())
	}

	return utils.OK(c, fiber.Map{"user": user, "token": token})
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID := c.Locals("userID").(string)
	user, err := h.users.FindAuthByID(userID)
	if err != nil {
		return utils.NotFound(c, "user")
	}
	return utils.OK(c, user)
}

func (h *AuthHandler) ChangePassword(c *fiber.Ctx) error {
	var input models.ChangePasswordInput
	if err := c.BodyParser(&input); err != nil {
		return utils.BadRequest(c, "Please check your password details and try again.")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.BadRequest(c, "Use a new password of at least 8 characters and enter it the same way twice.")
	}
	if err := h.auth.ChangePassword(c.Locals("userID").(string), input.CurrentPassword, input.NewPassword); err != nil {
		if err.Error() == "current password is incorrect" || err.Error() == "new password must be different from your current password" {
			return utils.BadRequest(c, err.Error())
		}
		return utils.Internal(c, err)
	}
	return utils.OKMessage(c, "Password updated. Sign in again with your new password.")
}
