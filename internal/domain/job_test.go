package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/gosync/internal/domain"
)

func TestJobStatus_IsValid(t *testing.T) {
	tests := []struct {
		status domain.JobStatus
		want   bool
	}{
		{domain.StatusPending, true},
		{domain.StatusProcessing, true},
		{domain.StatusSuccess, true},
		{domain.StatusFailed, true},
		{domain.StatusRetrying, true},
		{domain.StatusDead, true},
		{"INVALID", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.IsValid(); got != tt.want {
				t.Errorf("JobStatus(%q).IsValid() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

func TestJobStatus_IsTerminal(t *testing.T) {
	tests := []struct {
		status domain.JobStatus
		want   bool
	}{
		{domain.StatusSuccess, true},
		{domain.StatusDead, true},
		{domain.StatusPending, false},
		{domain.StatusProcessing, false},
		{domain.StatusFailed, false},
		{domain.StatusRetrying, false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.IsTerminal(); got != tt.want {
				t.Errorf("JobStatus(%q).IsTerminal() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

func TestNewJob(t *testing.T) {
	payload := json.RawMessage(`{"type": "test", "data": {"key": "value"}}`)
	job := domain.NewJob(payload, 3, "trace-123")

	if job.Status != domain.StatusPending {
		t.Errorf("NewJob status = %v, want %v", job.Status, domain.StatusPending)
	}
	if job.RetryCount != 0 {
		t.Errorf("NewJob retry_count = %d, want 0", job.RetryCount)
	}
	if job.MaxRetry != 3 {
		t.Errorf("NewJob max_retry = %d, want 3", job.MaxRetry)
	}
	if job.TraceID != "trace-123" {
		t.Errorf("NewJob trace_id = %s, want trace-123", job.TraceID)
	}
	if job.CreatedAt.IsZero() {
		t.Error("NewJob created_at should not be zero")
	}
}

func TestJob_CanRetry(t *testing.T) {
	job := domain.NewJob(json.RawMessage(`{}`), 3, "trace-1")

	// Should be able to retry when count < max
	if !job.CanRetry() {
		t.Error("Job should be able to retry when retry_count < max_retry")
	}

	// Increment to max
	job.RetryCount = 3
	if job.CanRetry() {
		t.Error("Job should not be able to retry when retry_count >= max_retry")
	}
}

func TestJob_StateTransitions(t *testing.T) {
	job := domain.NewJob(json.RawMessage(`{}`), 3, "trace-1")

	// PENDING → PROCESSING
	job.MarkProcessing()
	if job.Status != domain.StatusProcessing {
		t.Errorf("Expected PROCESSING, got %v", job.Status)
	}

	// PROCESSING → SUCCESS
	job.MarkSuccess()
	if job.Status != domain.StatusSuccess {
		t.Errorf("Expected SUCCESS, got %v", job.Status)
	}
	if job.Error != "" {
		t.Error("Error should be cleared on success")
	}

	// Reset for failure path test
	job2 := domain.NewJob(json.RawMessage(`{}`), 3, "trace-2")
	job2.MarkProcessing()

	// PROCESSING → FAILED
	job2.MarkFailed("something broke")
	if job2.Status != domain.StatusFailed {
		t.Errorf("Expected FAILED, got %v", job2.Status)
	}
	if job2.Error != "something broke" {
		t.Errorf("Expected error message, got %q", job2.Error)
	}

	// FAILED → RETRYING
	job2.IncrementRetry()
	job2.MarkRetrying()
	if job2.Status != domain.StatusRetrying {
		t.Errorf("Expected RETRYING, got %v", job2.Status)
	}
	if job2.RetryCount != 1 {
		t.Errorf("Expected retry_count=1, got %d", job2.RetryCount)
	}

	// Exhaust retries → DEAD
	job2.RetryCount = 3
	job2.MarkDead("max retries exceeded")
	if job2.Status != domain.StatusDead {
		t.Errorf("Expected DEAD, got %v", job2.Status)
	}
}
