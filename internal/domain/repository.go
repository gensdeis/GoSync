package domain

import "context"

// JobRepository는 Job 엔티티에 대한 영속성 계약을 정의합니다.
// 구현체는 고루틴-안전(goroutine-safe)해야 합니다.
type JobRepository interface {
	// Create는 새로운 작업을 영구 저장하고 ID를 설정합니다.
	Create(ctx context.Context, job *Job) error

	// GetByID는 고유 식별자로 작업을 조회합니다.
	GetByID(ctx context.Context, id string) (*Job, error)

	// ListByStatus는 상태별로 작업을 필터링하여 페이징 조회합니다.
	ListByStatus(ctx context.Context, status JobStatus, limit, offset int) ([]*Job, error)

	// UpdateStatus는 작업의 상태와 관련 필드를 원자적(atomically)으로 업데이트합니다.
	UpdateStatus(ctx context.Context, job *Job) error

	// Delete는 고유 식별자로 작업을 삭제합니다.
	Delete(ctx context.Context, id string) error
}

