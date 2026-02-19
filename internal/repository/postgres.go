package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gosync/internal/domain"
)

// PostgresJobRepository는 PostgreSQL을 사용하여 domain.JobRepository를 구현합니다.
type PostgresJobRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresJobRepository는 새로운 PostgresJobRepository를 생성합니다.
func NewPostgresJobRepository(pool *pgxpool.Pool) *PostgresJobRepository {
	return &PostgresJobRepository{pool: pool}
}

// Create는 새로운 작업을 데이터베이스에 영구 저장합니다.
func (r *PostgresJobRepository) Create(ctx context.Context, job *domain.Job) error {
	query := `
		INSERT INTO jobs (id, payload, status, retry_count, max_retry, trace_id, error, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	_, err := r.pool.Exec(ctx, query,
		job.ID, job.Payload, string(job.Status),
		job.RetryCount, job.MaxRetry, job.TraceID,
		job.Error, job.CreatedAt, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create job: %w", err)
	}
	return nil
}

// GetByID는 고유 식별자로 작업을 조회합니다.
func (r *PostgresJobRepository) GetByID(ctx context.Context, id string) (*domain.Job, error) {
	query := `
		SELECT id, payload, status, retry_count, max_retry, trace_id, error, created_at, updated_at
		FROM jobs WHERE id = $1
	`
	job := &domain.Job{}
	var status string

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&job.ID, &job.Payload, &status,
		&job.RetryCount, &job.MaxRetry, &job.TraceID,
		&job.Error, &job.CreatedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrJobNotFound
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	job.Status = domain.JobStatus(status)
	return job, nil
}

// ListByStatus는 상태별로 작업을 필터링하여 페이징 조회합니다.
func (r *PostgresJobRepository) ListByStatus(ctx context.Context, status domain.JobStatus, limit, offset int) ([]*domain.Job, error) {
	query := `
		SELECT id, payload, status, retry_count, max_retry, trace_id, error, created_at, updated_at
		FROM jobs WHERE status = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.pool.Query(ctx, query, string(status), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*domain.Job
	for rows.Next() {
		job := &domain.Job{}
		var s string
		if err := rows.Scan(
			&job.ID, &job.Payload, &s,
			&job.RetryCount, &job.MaxRetry, &job.TraceID,
			&job.Error, &job.CreatedAt, &job.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		job.Status = domain.JobStatus(s)
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// UpdateStatus는 작업의 상태와 관련 필드를 원자적(atomically)으로 업데이트합니다.
func (r *PostgresJobRepository) UpdateStatus(ctx context.Context, job *domain.Job) error {
	query := `
		UPDATE jobs
		SET status = $2, retry_count = $3, error = $4, updated_at = $5
		WHERE id = $1
	`
	result, err := r.pool.Exec(ctx, query,
		job.ID, string(job.Status), job.RetryCount, job.Error, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	if result.RowsAffected() == 0 {
		return domain.ErrJobNotFound
	}
	return nil
}

// Delete는 고유 식별자로 작업을 삭제합니다.
func (r *PostgresJobRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM jobs WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete job: %w", err)
	}

	if result.RowsAffected() == 0 {
		return domain.ErrJobNotFound
	}
	return nil
}
