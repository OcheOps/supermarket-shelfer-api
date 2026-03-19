package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ImpersonateHandler struct {
	users *repository.UserRepository
	jwt   *auth.JWTManager
}

func NewImpersonateHandler(users *repository.UserRepository, jwt *auth.JWTManager) *ImpersonateHandler {
	return &ImpersonateHandler{users: users, jwt: jwt}
}

// LoginAs allows super_admin to get tokens for any user (for support purposes).
func (h *ImpersonateHandler) LoginAs(w http.ResponseWriter, r *http.Request) {
	userID, err := urlParamUUID(r, "user_id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid user id")
		return
	}

	tenantID, err := urlParamUUID(r, "tenant_id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid tenant id")
		return
	}

	user, err := h.users.GetByID(r.Context(), tenantID, userID)
	if err != nil {
		response.Err(w, http.StatusNotFound, types.CodeNotFound, "user not found")
		return
	}

	pair, err := h.jwt.GenerateTokenPair(user)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, types.CodeInternalError, "failed to generate tokens")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"user_name":     user.Name,
		"user_role":     string(user.Role),
	})
}
