package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"go.uber.org/zap"

	"github.com/gosync/internal/domain"
	"github.com/gosync/pkg/logger"
)

// JobHandler는 작업 페이로드를 처리하기 위한 함수 서명을 정의합니다.
type JobHandler func(ctx context.Context, payload json.RawMessage) error

// Processor는 실제 작업 처리를 담당합니다.
type Processor struct {
	handlers map[string]JobHandler
	logger   *logger.Logger
}

// NewProcessor는 기본 핸들러와 함께 새로운 Processor를 생성합니다.
func NewProcessor(log *logger.Logger) *Processor {
	p := &Processor{
		handlers: make(map[string]JobHandler),
		logger:   log,
	}

	// 기본 핸들러 등록 (처리 시뮬레이션용)
	p.RegisterHandler("default", p.defaultHandler)

	return p
}

// RegisterHandler는 특정 작업 유형에 대한 핸들러를 등록합니다.
func (p *Processor) RegisterHandler(jobType string, handler JobHandler) {
	p.handlers[jobType] = handler
}

// Process는 작업 처리 로직을 실행합니다.
func (p *Processor) Process(ctx context.Context, job *domain.Job) error {
	// 페이로드에서 작업 유형 추출 (가능한 경우)
	var payload struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}

	jobType := "default"
	if err := json.Unmarshal(job.Payload, &payload); err == nil && payload.Type != "" {
		jobType = payload.Type
	}

	handler, ok := p.handlers[jobType]
	if !ok {
		handler = p.handlers["default"]
	}

	p.logger.InfoCtx(ctx, "executing job handler",
		zap.String("job_type", jobType),
	)

	// 컨텍스트와 함께 실행 (타임아웃 및 취소 준수)
	errCh := make(chan error, 1)
	go func() {
		errCh <- handler(ctx, job.Payload)
	}()

	select {
	case <-ctx.Done():
		return fmt.Errorf("job processing timed out or cancelled: %w", ctx.Err())
	case err := <-errCh:
		return err
	}
}

// defaultHandler는 랜덤한 처리 시간과 간헐적인 실패를 포함하여 작업 처리를 시뮬레이션합니다.
func (p *Processor) defaultHandler(ctx context.Context, payload json.RawMessage) error {
	// 처리 시간 시뮬레이션 (100ms - 2s)
	processingTime := time.Duration(100+rand.Intn(1900)) * time.Millisecond

	select {
	case <-time.After(processingTime):
		// 데모를 위해 약 20%의 확률로 실패 시뮬레이션
		if rand.Float64() < 0.2 {
			return fmt.Errorf("simulated processing error")
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
