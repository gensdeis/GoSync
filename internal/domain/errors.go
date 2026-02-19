package domain

import "errors"

// Domain-level errors used across the application.
var (
	// ErrJobNotFound 는 요청한 작업을 찾을 수 없음을 나타냅니다.
	ErrJobNotFound = errors.New("job not found")

	// ErrInvalidPayload 는 작업 페이로드가 잘못되었거나 누락되었음을 나타냅니다.
	ErrInvalidPayload = errors.New("invalid job payload")

	// ErrInvalidStatus 는 인식할 수 없는 작업 상태가 제공되었음을 나타냅니다.
	ErrInvalidStatus = errors.New("invalid job status")

	// ErrJobAlreadyTerminal 은 이미 최종 상태인 작업을 수정하려고 시도했음을 나타냅니다.
	ErrJobAlreadyTerminal = errors.New("job is already in a terminal state")

	// ErrQueueFull 은 큐가 허용 용량에 도달했음을 나타냅니다.
	ErrQueueFull = errors.New("queue is full")

	// ErrQueueUnavailable 은 큐 백엔드에 연결할 수 없음을 나타냅니다.
	ErrQueueUnavailable = errors.New("queue is unavailable")

	// ErrDatabaseUnavailable 은 데이터베이스 백엔드에 연결할 수 없음을 나타냅니다.
	ErrDatabaseUnavailable = errors.New("database is unavailable")

	// ErrDuplicateJob 은 동일한 멱등성 키를 가진 작업이 이미 존재함을 나타냅니다.
	ErrDuplicateJob = errors.New("duplicate job")
)
