package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type UserHandler struct {
	userService *service.UserService
}

func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req service.CreateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	if req.Name == "" || req.Email == "" || req.Password == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "name, email, and password are required")
		return
	}

	if !req.Role.IsValid() {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid role")
		return
	}

	if len(req.Password) < 8 {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "password must be at least 8 characters")
		return
	}

	user, err := h.userService.Create(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, user)
}

func (h *UserHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	userID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid user id")
		return
	}

	user, err := h.userService.GetByID(r.Context(), tenantID, userID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, user)
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)
	activeOnly := r.URL.Query().Get("include_inactive") != "true"

	users, total, err := h.userService.List(r.Context(), tenantID, activeOnly, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, users, params.Page, params.PerPage, total)
}

func (h *UserHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	userID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid user id")
		return
	}

	var req service.UpdateUserRoleRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())
	req.UserID = userID

	if !req.Role.IsValid() {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid role")
		return
	}

	if err := h.userService.UpdateRole(r.Context(), req); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *UserHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid user id")
		return
	}

	var req service.ChangePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())
	req.UserID = userID

	if len(req.NewPassword) < 8 {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "password must be at least 8 characters")
		return
	}

	if err := h.userService.ChangePassword(r.Context(), req); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *UserHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	userID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid user id")
		return
	}

	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())

	if err := h.userService.Deactivate(r.Context(), tenantID, actorID, userID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}
