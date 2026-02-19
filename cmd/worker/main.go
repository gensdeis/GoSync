package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gosync/internal/config"
	"github.com/gosync/internal/infra"
	"github.com/gosync/internal/queue"
	"github.com/gosync/internal/repository"
	"github.com/gosync/internal/worker"
	"github.com/gosync/pkg/logger"
	"github.com/gosync/pkg/metrics"
)

func main() {
	// 의존성 초기화
	log := logger.New()
	defer log.Sync()

	cfg := config.Load()
	m := metrics.New()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// PostgreSQL 연결
	pgPool, err := infra.NewPostgresPool(ctx, cfg.Postgres)
	if err != nil {
		log.Fatal("PostgreSQL 연결 실패: " + err.Error())
	}
	defer pgPool.Close()

	// Redis 연결
	redisClient, err := infra.NewRedisClient(ctx, cfg.Redis)
	if err != nil {
		log.Fatal("Redis 연결 실패: " + err.Error())
	}
	defer redisClient.Close()

	// 큐 생성 (호스트네임 기반의 고유한 컨슈머 이름 사용)
	hostname, _ := os.Hostname()
	consumerName := fmt.Sprintf("worker-%s-%d", hostname, os.Getpid())

	jobQueue, err := queue.NewRedisQueue(ctx, redisClient, consumerName)
	if err != nil {
		log.Fatal("Redis 큐 생성 실패: " + err.Error())
	}

	// 계층 연결
	jobRepo := repository.NewPostgresJobRepository(pgPool)
	processor := worker.NewProcessor(log)
	recovery := worker.NewRecovery(jobQueue, jobRepo, log, m)
	pool := worker.NewPool(cfg.Worker, jobQueue, jobRepo, processor, recovery, log, m)

	// 워커 풀 시작
	pool.Start(ctx)

	// 주기적으로 큐 메트릭 업데이트
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pool.UpdateQueueMetrics(ctx)
			}
		}
	}()

	log.Info(fmt.Sprintf("워커 시작됨 (고루틴: %d, 컨슈머: %s)", cfg.Worker.Count, consumerName))

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Info("종료 신호 수신, 진행 중인 작업 완료 대기 중...")

	// 컨텍스트 취소로 워커가 새로운 작업을 받지 않도록 함
	cancel()

	// 모든 진행 중인 작업 완료 대기
	pool.Stop()

	log.Info("워커가 안전하게 종료되었습니다")
}
