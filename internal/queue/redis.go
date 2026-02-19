package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/gosync/internal/domain"
)

const (
	// 스트림 키
	jobStream     = "gosync:jobs"
	deadStream    = "gosync:jobs:dead"
	consumerGroup = "gosync-workers"

	// XREADGROUP을 위한 블로킹 타임아웃
	blockTimeout = 5 * time.Second

	// 고아 메시지 회수(Claim)를 위한 유휴 임계값 (30초)
	pendingIdleThreshold = 30000 // 밀리초
)

// RedisQueue는 Redis Streams를 사용하여 Queue 인터페이스를 구현합니다.
type RedisQueue struct {
	client       *redis.Client
	consumerName string
}

// NewRedisQueue는 새로운 RedisQueue를 생성하고 컨슈머 그룹이 존재하는지 확인합니다.
func NewRedisQueue(ctx context.Context, client *redis.Client, consumerName string) (*RedisQueue, error) {
	q := &RedisQueue{
		client:       client,
		consumerName: consumerName,
	}

	// 컨슈머 그룹 생성 (이미 존재하면 에러 무시)
	err := client.XGroupCreateMkStream(ctx, jobStream, consumerGroup, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return nil, fmt.Errorf("failed to create consumer group: %w", err)
	}

	return q, nil
}

// Enqueue는 Redis Stream에 작업을 추가합니다.
func (q *RedisQueue) Enqueue(ctx context.Context, job *domain.Job) error {
	data, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("failed to marshal job: %w", err)
	}

	_, err = q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: jobStream,
		Values: map[string]interface{}{
			"job_id":  job.ID,
			"payload": string(data),
		},
	}).Result()
	if err != nil {
		return fmt.Errorf("failed to enqueue job: %w", err)
	}

	return nil
}

// Dequeue는 컨슈머 그룹을 사용하여 스트림에서 다음 사용 가능한 작업을 읽습니다.
// 이 호출은 블로킹 호출이며 새 메시지를 위해 blockTimeout까지 대기합니다.
func (q *RedisQueue) Dequeue(ctx context.Context) (*domain.Job, string, error) {
	streams, err := q.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    consumerGroup,
		Consumer: q.consumerName,
		Streams:  []string{jobStream, ">"},
		Count:    1,
		Block:    blockTimeout,
	}).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, "", nil // No message available
		}
		return nil, "", fmt.Errorf("failed to dequeue: %w", err)
	}

	if len(streams) == 0 || len(streams[0].Messages) == 0 {
		return nil, "", nil
	}

	msg := streams[0].Messages[0]
	payloadStr, ok := msg.Values["payload"].(string)
	if !ok {
		return nil, msg.ID, fmt.Errorf("invalid payload in message %s", msg.ID)
	}

	var job domain.Job
	if err := json.Unmarshal([]byte(payloadStr), &job); err != nil {
		return nil, msg.ID, fmt.Errorf("failed to unmarshal job from message %s: %w", msg.ID, err)
	}

	return &job, msg.ID, nil
}

// Ack는 메시지 처리가 성공했음을 확인합니다.
func (q *RedisQueue) Ack(ctx context.Context, messageID string) error {
	if err := q.client.XAck(ctx, jobStream, consumerGroup, messageID).Err(); err != nil {
		return fmt.Errorf("failed to ack message %s: %w", messageID, err)
	}
	return nil
}

// MoveToDeadLetter는 실패한 작업을 Dead Letter 스트림으로 이동시킵니다.
func (q *RedisQueue) MoveToDeadLetter(ctx context.Context, job *domain.Job, reason string) error {
	data, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("failed to marshal job for DLQ: %w", err)
	}

	_, err = q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: deadStream,
		Values: map[string]interface{}{
			"job_id":  job.ID,
			"payload": string(data),
			"reason":  reason,
			"died_at": time.Now().UTC().Format(time.RFC3339),
		},
	}).Result()
	if err != nil {
		return fmt.Errorf("failed to move job to DLQ: %w", err)
	}

	return nil
}

// PendingJobs는 할당되었으나 아직 확인되지 않은(acknowledged) 작업들을 반환합니다.
func (q *RedisQueue) PendingJobs(ctx context.Context) ([]*PendingJob, error) {
	pending, err := q.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: jobStream,
		Group:  consumerGroup,
		Start:  "-",
		End:    "+",
		Count:  100,
		Idle:   time.Duration(pendingIdleThreshold) * time.Millisecond,
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to get pending jobs: %w", err)
	}

	var jobs []*PendingJob
	for _, p := range pending {
		jobs = append(jobs, &PendingJob{
			MessageID:     p.ID,
			ConsumerName:  p.Consumer,
			IdleTime:      p.Idle.Milliseconds(),
			DeliveryCount: p.RetryCount,
		})
	}

	return jobs, nil
}

// ClaimPending claims an orphaned pending job for reprocessing.
func (q *RedisQueue) ClaimPending(ctx context.Context, messageID string) (*domain.Job, error) {
	messages, err := q.client.XClaim(ctx, &redis.XClaimArgs{
		Stream:   jobStream,
		Group:    consumerGroup,
		Consumer: q.consumerName,
		MinIdle:  time.Duration(pendingIdleThreshold) * time.Millisecond,
		Messages: []string{messageID},
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to claim message %s: %w", messageID, err)
	}

	if len(messages) == 0 {
		return nil, nil // Already claimed by another consumer
	}

	payloadStr, ok := messages[0].Values["payload"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid payload in claimed message %s", messageID)
	}

	var job domain.Job
	if err := json.Unmarshal([]byte(payloadStr), &job); err != nil {
		return nil, fmt.Errorf("failed to unmarshal claimed job: %w", err)
	}

	return &job, nil
}

// Len은 스트림의 현재 메시지 수를 반환합니다.
func (q *RedisQueue) Len(ctx context.Context) (int64, error) {
	length, err := q.client.XLen(ctx, jobStream).Result()
	if err != nil {
		return 0, fmt.Errorf("failed to get queue length: %w", err)
	}
	return length, nil
}

// Close는 Redis 클라이언트 연결을 정상적으로 종료합니다.
func (q *RedisQueue) Close() error {
	return q.client.Close()
}
