package worker

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/gosync/internal/config"
	"github.com/gosync/internal/domain"
	"github.com/gosync/internal/queue"
	"github.com/gosync/pkg/logger"
	"github.com/gosync/pkg/metrics"
)

// Pool은 큐에서 작업을 소비하는 워커 고루틴 풀을 관리합니다.
type Pool struct {
	cfg        config.WorkerConfig
	queue      queue.Queue
	repo       domain.JobRepository
	processor  *Processor
	recovery   *Recovery
	logger     *logger.Logger
	metrics    *metrics.Metrics
	wg         sync.WaitGroup
	cancelFunc context.CancelFunc
}

// NewPool은 새로운 워커 풀을 생성합니다.
func NewPool(
	cfg config.WorkerConfig,
	q queue.Queue,
	repo domain.JobRepository,
	proc *Processor,
	rec *Recovery,
	log *logger.Logger,
	m *metrics.Metrics,
) *Pool {
	return &Pool{
		cfg:       cfg,
		queue:     q,
		repo:      repo,
		processor: proc,
		recovery:  rec,
		logger:    log,
		metrics:   m,
	}
}

// Start는 설정된 수의 워커와 함께 워커 풀을 시작합니다.
func (p *Pool) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	p.cancelFunc = cancel

	// 정상 처리를 시작하기 전에 고아 작업(Orphaned Job)을 복구합니다.
	p.recovery.RecoverPending(ctx)

	p.logger.Info("starting worker pool",
		zap.Int("worker_count", p.cfg.Count),
	)

	for i := 0; i < p.cfg.Count; i++ {
		p.wg.Add(1)
		go p.run(ctx, i)
	}
}

// Stop은 워커 풀을 우아하게 종료합니다(Graceful Shutdown).
// 컨텍스트를 취소하고 모든 진행 중인 작업이 완료될 때까지 기다립니다.
func (p *Pool) Stop() {
	p.logger.Info("stopping worker pool, waiting for in-flight jobs...")

	if p.cancelFunc != nil {
		p.cancelFunc()
	}

	p.wg.Wait()
	p.logger.Info("worker pool stopped")
}

// run은 단일 워커 고루틴을 위한 메인 루프입니다.
func (p *Pool) run(ctx context.Context, workerID int) {
	defer p.wg.Done()

	workerName := fmt.Sprintf("worker-%d", workerID)
	p.logger.Info("worker started", zap.String("worker", workerName))

	for {
		select {
		case <-ctx.Done():
			p.logger.Info("worker shutting down", zap.String("worker", workerName))
			return
		default:
			p.processNextJob(ctx, workerName)
		}
	}
}

// processNextJob은 작업을 하나 가져와서(Dequeue) 처리합니다.
func (p *Pool) processNextJob(ctx context.Context, workerName string) {
	// 작업 가져오기 (Dequeue)
	job, messageID, err := p.queue.Dequeue(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return // 컨텍스트 취소됨, 종료 중
		}
		p.logger.ErrorCtx(ctx, "failed to dequeue job",
			zap.String("worker", workerName),
			zap.Error(err),
		)
		time.Sleep(1 * time.Second) // 에러 발생 시 잠시 대기 (Back off)
		return
	}

	if job == nil {
		return // 사용 가능한 작업 없음
	}

	// Trace ID와 Job ID 정보를 컨텍스트에 추가
	jobCtx := logger.WithTraceID(ctx, job.TraceID)
	jobCtx = logger.WithJobID(jobCtx, job.ID)

	p.metrics.WorkerActiveCount.Inc()
	defer p.metrics.WorkerActiveCount.Dec()

	// 이 특정 작업을 위한 타임아웃 컨텍스트 생성
	jobCtx, cancel := context.WithTimeout(jobCtx, p.cfg.JobTimeout)
	defer cancel()

	p.logger.InfoCtx(jobCtx, "processing job",
		zap.String("worker", workerName),
		zap.String("status", string(job.Status)),
	)

	// DB에 처리 중(PROCESSING) 상태로 표시
	job.MarkProcessing()
	if err := p.repo.UpdateStatus(jobCtx, job); err != nil {
		p.logger.ErrorCtx(jobCtx, "failed to update job status to PROCESSING", zap.Error(err))
	}

	// 작업 처리 수행
	start := time.Now()
	processErr := p.processor.Process(jobCtx, job)
	duration := time.Since(start).Seconds()

	if processErr != nil {
		p.handleFailure(jobCtx, job, messageID, processErr, duration)
	} else {
		p.handleSuccess(jobCtx, job, messageID, duration)
	}
}

// handleSuccess는 작업을 성공적으로 완료된 것으로 표시합니다.
func (p *Pool) handleSuccess(ctx context.Context, job *domain.Job, messageID string, duration float64) {
	job.MarkSuccess()
	if err := p.repo.UpdateStatus(ctx, job); err != nil {
		p.logger.ErrorCtx(ctx, "failed to update job status to SUCCESS", zap.Error(err))
	}

	if err := p.queue.Ack(ctx, messageID); err != nil {
		p.logger.ErrorCtx(ctx, "failed to ack message", zap.Error(err))
	}

	p.metrics.JobProcessedTotal.WithLabelValues("success").Inc()
	p.metrics.JobDuration.WithLabelValues("success").Observe(duration)

	p.logger.InfoCtx(ctx, "job completed successfully",
		zap.Float64("duration_seconds", duration),
	)
}

// handleFailure는 재시도 로직을 적용하거나 작업을 Dead Letter Queue로 이동시킵니다.
func (p *Pool) handleFailure(ctx context.Context, job *domain.Job, messageID string, processErr error, duration float64) {
	p.logger.ErrorCtx(ctx, "job processing failed",
		zap.Error(processErr),
		zap.Int("retry_count", job.RetryCount),
		zap.Int("max_retry", job.MaxRetry),
	)

	p.metrics.JobProcessedTotal.WithLabelValues("failed").Inc()
	p.metrics.JobDuration.WithLabelValues("failed").Observe(duration)

	// 현재 메시지는 무조건 Ack 처리 (재시도를 위해 다시 Enqueue하거나 DLQ로 이동하므로)
	if err := p.queue.Ack(ctx, messageID); err != nil {
		p.logger.ErrorCtx(ctx, "failed to ack failed message", zap.Error(err))
	}

	if job.CanRetry() {
		// 지수 백오프(Exponential Backoff)로 재시도
		job.IncrementRetry()
		job.MarkRetrying()

		delay := p.calculateBackoff(job.RetryCount)
		p.logger.InfoCtx(ctx, "scheduling retry",
			zap.Int("retry_count", job.RetryCount),
			zap.Duration("delay", delay),
		)

		if err := p.repo.UpdateStatus(ctx, job); err != nil {
			p.logger.ErrorCtx(ctx, "failed to update job status to RETRYING", zap.Error(err))
		}

		// 백오프 지연 후 다시 Enqueue
		time.Sleep(delay)
		if err := p.queue.Enqueue(ctx, job); err != nil {
			p.logger.ErrorCtx(ctx, "failed to re-enqueue job for retry", zap.Error(err))
		}

		p.metrics.JobRetryTotal.Inc()
	} else {
		// Dead Letter Queue로 이동
		p.logger.WarnCtx(ctx, "max retries exceeded, moving to DLQ",
			zap.Int("retry_count", job.RetryCount),
		)

		job.MarkDead(processErr.Error())
		if err := p.repo.UpdateStatus(ctx, job); err != nil {
			p.logger.ErrorCtx(ctx, "failed to update job status to DEAD", zap.Error(err))
		}

		if err := p.queue.MoveToDeadLetter(ctx, job, processErr.Error()); err != nil {
			p.logger.ErrorCtx(ctx, "failed to move job to DLQ", zap.Error(err))
		}

		p.metrics.JobDeadTotal.Inc()
		p.metrics.JobFailedTotal.WithLabelValues("max_retries_exceeded").Inc()
	}
}

// calculateBackoff는 지수 백오프 지연 시간을 계산합니다.
func (p *Pool) calculateBackoff(retryCount int) time.Duration {
	delay := p.cfg.BaseDelay * time.Duration(math.Pow(2, float64(retryCount-1)))
	if delay > p.cfg.MaxDelay {
		delay = p.cfg.MaxDelay
	}
	return delay
}

// UpdateQueueMetrics는 큐 깊이(Queue Depth) 게이지를 업데이트합니다.
func (p *Pool) UpdateQueueMetrics(ctx context.Context) {
	length, err := p.queue.Len(ctx)
	if err != nil {
		p.logger.ErrorCtx(ctx, "failed to get queue length", zap.Error(err))
		return
	}
	p.metrics.QueueDepth.WithLabelValues("jobs").Set(float64(length))
}
