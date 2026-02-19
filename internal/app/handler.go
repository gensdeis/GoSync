package app

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/gosync/internal/domain"
	"github.com/gosync/internal/usecase"
	"github.com/gosync/pkg/logger"
	"github.com/gosync/pkg/middleware"
)

// Handler는 HTTP 핸들러 의존성을 보유합니다.
type Handler struct {
	jobUseCase *usecase.JobUseCase
	logger     *logger.Logger
}

// NewHandler는 새로운 Handler를 생성합니다.
func NewHandler(jobUC *usecase.JobUseCase, log *logger.Logger) *Handler {
	return &Handler{
		jobUseCase: jobUC,
		logger:     log,
	}
}

// RegisterRoutes는 주어진 Chi 라우터에 모든 API 라우트를 등록합니다.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/jobs", func(r chi.Router) {
		r.Post("/", h.CreateJob)
		r.Get("/", h.ListJobs)
		r.Get("/{id}", h.GetJob)
		r.Delete("/{id}", h.DeleteJob)
	})
}

// CreateJob은 POST /jobs 요청을 처리합니다.
func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var req usecase.CreateJobRequest
	if err := middleware.ValidateJSON(r, &req); err != nil {
		middleware.RespondError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	job, err := h.jobUseCase.CreateJob(r.Context(), req)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidPayload) {
			middleware.RespondError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.logger.ErrorCtx(r.Context(), "failed to create job")
		middleware.RespondError(w, http.StatusInternalServerError, "failed to create job")
		return
	}

	middleware.RespondJSON(w, http.StatusCreated, job)
}

// GetJob은 GET /jobs/{id} 요청을 처리합니다.
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		middleware.RespondError(w, http.StatusBadRequest, "job id is required")
		return
	}

	job, err := h.jobUseCase.GetJob(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrJobNotFound) {
			middleware.RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		h.logger.ErrorCtx(r.Context(), "failed to get job")
		middleware.RespondError(w, http.StatusInternalServerError, "failed to get job")
		return
	}

	middleware.RespondJSON(w, http.StatusOK, job)
}

// ListJobs는 GET /jobs?status=&limit=&offset= 요청을 처리합니다.
func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	statusParam := r.URL.Query().Get("status")
	if statusParam == "" {
		statusParam = "PENDING"
	}

	status := domain.JobStatus(statusParam)
	if !status.IsValid() {
		middleware.RespondError(w, http.StatusBadRequest, "invalid status: "+statusParam)
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	jobs, err := h.jobUseCase.ListJobs(r.Context(), status, limit, offset)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidStatus) {
			middleware.RespondError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.logger.ErrorCtx(r.Context(), "failed to list jobs")
		middleware.RespondError(w, http.StatusInternalServerError, "failed to list jobs")
		return
	}

	middleware.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"jobs":   jobs,
		"limit":  limit,
		"offset": offset,
	})
}

// DeleteJob은 DELETE /jobs/{id} 요청을 처리합니다.
func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		middleware.RespondError(w, http.StatusBadRequest, "job id is required")
		return
	}

	err := h.jobUseCase.DeleteJob(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrJobNotFound) {
			middleware.RespondError(w, http.StatusNotFound, "job not found")
			return
		}
		h.logger.ErrorCtx(r.Context(), "failed to delete job")
		middleware.RespondError(w, http.StatusInternalServerError, "failed to delete job")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
