package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ImportHandler struct {
	imports *service.ImportService
}

func NewImportHandler(imports *service.ImportService) *ImportHandler {
	return &ImportHandler{imports: imports}
}

func (h *ImportHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil { // 10MB limit
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "file too large or invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "file is required")
		return
	}
	defer file.Close()

	// Sanitize filename — strip path components, limit length
	filename := sanitizeFilename(header.Filename)
	if filename == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid filename")
		return
	}

	// Validate file extension
	lower := strings.ToLower(filename)
	fileType := ""
	if strings.HasSuffix(lower, ".csv") {
		fileType = "csv"
	} else if strings.HasSuffix(lower, ".xlsx") {
		fileType = "xlsx"
	}
	if fileType == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "only CSV and XLSX files are supported")
		return
	}

	// Parse optional mapping from form field
	var mapping domain.ColumnMapping
	if mappingStr := r.FormValue("mapping"); mappingStr != "" {
		if err := json.Unmarshal([]byte(mappingStr), &mapping); err != nil {
			response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid mapping JSON")
			return
		}
	}

	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())

	job, err := h.imports.UploadAndParse(r.Context(), service.UploadInput{
		TenantID: tenantID,
		ActorID:  actorID,
		Filename: filename,
		FileType: fileType,
		Mapping:  mapping,
		FileBody: file,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, job)
}

func (h *ImportHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	jobs, total, err := h.imports.ListJobs(r.Context(), tenantID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, jobs, params.Page, params.PerPage, total)
}

func (h *ImportHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	jobID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid job id")
		return
	}

	job, err := h.imports.GetJob(r.Context(), tenantID, jobID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, job)
}

func (h *ImportHandler) GetRows(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	jobID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid job id")
		return
	}

	params := paginationFromRequest(r)
	statusFilter := r.URL.Query().Get("status")

	rows, total, err := h.imports.GetRows(r.Context(), tenantID, jobID, statusFilter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, rows, params.Page, params.PerPage, total)
}

func (h *ImportHandler) Commit(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())
	jobID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid job id")
		return
	}

	job, err := h.imports.Commit(r.Context(), tenantID, jobID, actorID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, job)
}

// --- Admin ---

func (h *ImportHandler) AdminListJobs(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)

	jobs, total, err := h.imports.AdminListJobs(r.Context(), params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, jobs, params.Page, params.PerPage, total)
}

func (h *ImportHandler) AdminGetJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid job id")
		return
	}

	job, err := h.imports.AdminGetJob(r.Context(), jobID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, job)
}
