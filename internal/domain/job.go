package domain

import (
	"encoding/json"
	"time"
)

// JobStatus는 처리 파이프라인 내에서 작업의 현재 상태를 나타냅니다.
type JobStatus string

const (
	StatusPending    JobStatus = "PENDING"    // 작업 생성됨, 대기 중
	StatusProcessing JobStatus = "PROCESSING" // 워커가 처리 중
	StatusSuccess    JobStatus = "SUCCESS"    // 처리 성공
	StatusFailed     JobStatus = "FAILED"     // 처리 일시 실패 (재시도 대기)
	StatusRetrying   JobStatus = "RETRYING"   // 재시도 큐에 들어감
	StatusDead       JobStatus = "DEAD"       // 최대 재시도 횟수 초과 (DLQ 이동)
)

// ValidStatuses는 검증을 위한 유효한 작업 상태 목록입니다.
var ValidStatuses = []JobStatus{
	StatusPending, StatusProcessing, StatusSuccess,
	StatusFailed, StatusRetrying, StatusDead,
}

// IsValid는 상태 값이 유효한지 검사합니다.
func (s JobStatus) IsValid() bool {
	for _, v := range ValidStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// IsTerminal은 상태가 최종 상태(성공 또는 완전 실패)인지 확인합니다.
func (s JobStatus) IsTerminal() bool {
	return s == StatusSuccess || s == StatusDead
}

// Job은 분산 워커 풀에서 처리할 작업 단위(Task)를 나타냅니다.
type Job struct {
	ID         string          `json:"id"`
	Payload    json.RawMessage `json:"payload"`
	Status     JobStatus       `json:"status"`
	RetryCount int             `json:"retry_count"`
	MaxRetry   int             `json:"max_retry"`
	TraceID    string          `json:"trace_id"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// NewJob은 기본 설정값으로 새로운 작업 인스턴스를 생성합니다.
func NewJob(payload json.RawMessage, maxRetry int, traceID string) *Job {
	now := time.Now().UTC()
	return &Job{
		Payload:    payload,
		Status:     StatusPending,
		RetryCount: 0,
		MaxRetry:   maxRetry,
		TraceID:    traceID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// CanRetry는 작업을 재시도할 수 있는지 확인합니다.
func (j *Job) CanRetry() bool {
	return j.RetryCount < j.MaxRetry
}

// IncrementRetry는 재시도 횟수를 증가시키고 타임스탬프를 업데이트합니다.
func (j *Job) IncrementRetry() {
	j.RetryCount++
	j.UpdatedAt = time.Now().UTC()
}

// MarkProcessing은 작업 상태를 처리 중(PROCESSING)으로 변경합니다.
func (j *Job) MarkProcessing() {
	j.Status = StatusProcessing
	j.UpdatedAt = time.Now().UTC()
}

// MarkSuccess는 작업 상태를 성공(SUCCESS)으로 변경합니다.
func (j *Job) MarkSuccess() {
	j.Status = StatusSuccess
	j.Error = ""
	j.UpdatedAt = time.Now().UTC()
}

// MarkFailed는 에러 메시지와 함께 작업 상태를 실패(FAILED)로 변경합니다.
func (j *Job) MarkFailed(errMsg string) {
	j.Status = StatusFailed
	j.Error = errMsg
	j.UpdatedAt = time.Now().UTC()
}

// MarkRetrying은 작업 상태를 재시도 중(RETRYING)으로 변경합니다.
func (j *Job) MarkRetrying() {
	j.Status = StatusRetrying
	j.UpdatedAt = time.Now().UTC()
}

// MarkDead는 작업 상태를 완전 실패(DEAD, DLQ 이동)로 변경합니다.
func (j *Job) MarkDead(errMsg string) {
	j.Status = StatusDead
	j.Error = errMsg
	j.UpdatedAt = time.Now().UTC()
}
