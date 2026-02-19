package worker

import (
	"context"

	"go.uber.org/zap"

	"github.com/gosync/internal/domain"
	"github.com/gosync/internal/queue"
	"github.com/gosync/pkg/logger"
	"github.com/gosync/pkg/metrics"
)

// Recovery는 충돌한 워커로부터 고아 작업(Orphaned Job)의 복구를 처리합니다.
type Recovery struct {
	queue   queue.Queue
	repo    domain.JobRepository
	logger  *logger.Logger
	metrics *metrics.Metrics
}

// NewRecovery는 새로운 Recovery 인스턴스를 생성합니다.
func NewRecovery(q queue.Queue, repo domain.JobRepository, log *logger.Logger, m *metrics.Metrics) *Recovery {
	return &Recovery{
		queue:   q,
		repo:    repo,
		logger:  log,
		metrics: m,
	}
}

// RecoverPending은 고아 상태의 보류 중인 작업을 스캔하여 다시 가져옵니다(Re-claim).
// 이 메서드는 워커가 시작될 때 충돌한 워커가 남긴 작업을 수거하기 위해 호출되어야 합니다.
func (r *Recovery) RecoverPending(ctx context.Context) {
	pending, err := r.queue.PendingJobs(ctx)
	if err != nil {
		r.logger.ErrorCtx(ctx, "failed to get pending jobs for recovery", zap.Error(err))
		return
	}

	if len(pending) == 0 {
		r.logger.Info("no orphaned jobs to recover")
		return
	}

	r.logger.Info("recovering orphaned jobs",
		zap.Int("count", len(pending)),
	)

	recovered := 0
	for _, p := range pending {
		job, err := r.queue.ClaimPending(ctx, p.MessageID)
		if err != nil {
			r.logger.ErrorCtx(ctx, "failed to claim pending job",
				zap.String("message_id", p.MessageID),
				zap.Error(err),
			)
			continue
		}

		if job == nil {
			continue // 이미 다른 컨슈머에 의해 회수됨(Claimed)
		}

		// 재처리를 위해 작업 상태 초기화
		jobCtx := logger.WithTraceID(ctx, job.TraceID)
		jobCtx = logger.WithJobID(jobCtx, job.ID)

		r.logger.InfoCtx(jobCtx, "recovered orphaned job",
			zap.String("message_id", p.MessageID),
			zap.Int64("idle_ms", p.IdleTime),
			zap.Int64("delivery_count", p.DeliveryCount),
		)

		// 재처리를 위해 DB 상태를 PENDING으로 업데이트
		job.Status = domain.StatusPending
		if err := r.repo.UpdateStatus(jobCtx, job); err != nil {
			r.logger.ErrorCtx(jobCtx, "failed to reset recovered job status", zap.Error(err))
		}

		recovered++
	}

	r.logger.Info("orphan recovery complete",
		zap.Int("recovered", recovered),
		zap.Int("total_pending", len(pending)),
	)
}
