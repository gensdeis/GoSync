package queue

import (
	"context"

	"github.com/gosync/internal/domain"
)

// Queue는 작업 큐 연산을 위한 인터페이스를 정의합니다.
type Queue interface {
	// Enqueue는 작업을 처리 큐에 추가합니다.
	Enqueue(ctx context.Context, job *domain.Job) error

	// Dequeue는 큐에서 다음 사용 가능한 작업을 읽어옵니다 (블로킹).
	// 작업과 확인(Acknowledgment)을 위한 메시지 ID를 반환합니다.
	Dequeue(ctx context.Context) (*domain.Job, string, error)

	// Ack는 메시지 처리가 성공했음을 확인합니다.
	Ack(ctx context.Context, messageID string) error

	// MoveToDeadLetter는 실패한 작업을 Dead Letter Queue로 이동시킵니다.
	MoveToDeadLetter(ctx context.Context, job *domain.Job, reason string) error

	// PendingJobs는 할당되었으나 아직 확인되지 않은(acknowledged) 작업들을 반환합니다.
	PendingJobs(ctx context.Context) ([]*PendingJob, error)

	// ClaimPending은 고아 상태의(orphaned) 보류 중인 작업을 재처리를 위해 가져옵니다.
	ClaimPending(ctx context.Context, messageID string) (*domain.Job, error)

	// Len은 현재 큐의 깊이(대기 중인 작업 수)를 반환합니다.
	Len(ctx context.Context) (int64, error)

	// Close는 큐 연결을 정상적으로 종료합니다.
	Close() error
}

// PendingJob은 할당되었으나 확인되지 않은 작업을 나타냅니다.
type PendingJob struct {
	MessageID    string
	ConsumerName string
	IdleTime     int64 // 마지막 전달 이후 경과 시간 (밀리초)
	DeliveryCount int64
}
