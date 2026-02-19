package usecase

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/gosync/internal/domain"
	"github.com/gosync/internal/queue"
	"github.com/gosync/pkg/logger"
)

// JobUseCase는 리포지토리와 큐 사이의 작업 연산을 조정(Orchestrate)합니다.
type JobUseCase struct {
	repo   domain.JobRepository
	queue  queue.Queue
	logger *logger.Logger
}

// NewJobUseCase는 새로운 JobUseCase를 생성합니다.
func NewJobUseCase(repo domain.JobRepository, q queue.Queue, log *logger.Logger) *JobUseCase {
	return &JobUseCase{
		repo:   repo,
		queue:  q,
		logger: log,
	}
}

// CreateJobRequest는 새로운 작업을 생성하기 위한 입력을 나타냅니다.
type CreateJobRequest struct {
	Payload  json.RawMessage `json:"payload" validate:"required"`
	MaxRetry int             `json:"max_retry,omitempty"`
}

// CreateJob은 새로운 작업을 생성하고, 영구 저장하며, 처리를 위해 큐에 추가합니다.
func (uc *JobUseCase) CreateJob(ctx context.Context, req CreateJobRequest) (*domain.Job, error) {
	if len(req.Payload) == 0 {
		return nil, domain.ErrInvalidPayload
	}

	// JSON 유효성 검사
	if !json.Valid(req.Payload) {
		return nil, domain.ErrInvalidPayload
	}

	maxRetry := req.MaxRetry
	if maxRetry <= 0 {
		maxRetry = 3 // 기본값
	}

	// 컨텍스트에서 trace_id 추출
	traceID := logger.TraceIDFromContext(ctx)
	if traceID == "" {
		traceID = uuid.New().String()
	}

	job := domain.NewJob(req.Payload, maxRetry, traceID)
	job.ID = uuid.New().String()

	// 데이터베이스에 저장
	if err := uc.repo.Create(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	// 처리를 위해 큐에 추가(Enqueue)
	if err := uc.queue.Enqueue(ctx, job); err != nil {
		// 큐 추가 실패 시 DB 항목 정리 시도
		_ = uc.repo.Delete(ctx, job.ID)
		return nil, fmt.Errorf("failed to enqueue job: %w", err)
	}

	// 성공 로그 기록 (trace_id 포함)
	logCtx := logger.WithTraceID(ctx, job.TraceID)
	uc.logger.InfoCtx(logCtx, "작업이 생성되고 큐에 추가되었습니다")

	return job, nil
}

// GetJob은 ID로 작업을 조회합니다.
func (uc *JobUseCase) GetJob(ctx context.Context, id string) (*domain.Job, error) {
	job, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// ListJobs는 상태별로 필터링된 작업 목록을 조회합니다.
func (uc *JobUseCase) ListJobs(ctx context.Context, status domain.JobStatus, limit, offset int) ([]*domain.Job, error) {
	if !status.IsValid() {
		return nil, domain.ErrInvalidStatus
	}

	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	return uc.repo.ListByStatus(ctx, status, limit, offset)
}

// DeleteJob은 ID로 작업을 삭제합니다.
func (uc *JobUseCase) DeleteJob(ctx context.Context, id string) error {
	// 먼저 작업이 존재하는지 확인
	job, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	// 최종 상태인 작업만 삭제 허용
	if !job.Status.IsTerminal() && job.Status != domain.StatusPending {
		return fmt.Errorf("cannot delete job in %s status", job.Status)
	}

	return uc.repo.Delete(ctx, id)
}
