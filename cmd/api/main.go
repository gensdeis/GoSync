package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/gosync/internal/app"
	"github.com/gosync/internal/config"
	"github.com/gosync/internal/infra"
	"github.com/gosync/internal/queue"
	"github.com/gosync/internal/repository"
	"github.com/gosync/internal/usecase"
	"github.com/gosync/pkg/logger"
	"github.com/gosync/pkg/metrics"
	"github.com/gosync/pkg/middleware"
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

	// 큐 생성
	jobQueue, err := queue.NewRedisQueue(ctx, redisClient, "api-server")
	if err != nil {
		log.Fatal("Redis 큐 생성 실패: " + err.Error())
	}

	// 계층 연결 (Clean Architecture 의존성 주입)
	jobRepo := repository.NewPostgresJobRepository(pgPool)
	jobUseCase := usecase.NewJobUseCase(jobRepo, jobQueue, log)
	handler := app.NewHandler(jobUseCase, log)

	// Chi 라우터 및 미들웨어 설정
	r := chi.NewRouter()
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(middleware.MetricsMiddleware(m))

	// 헬스 체크 엔드포인트
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		middleware.RespondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Prometheus 메트릭 엔드포인트
	r.Handle("/metrics", promhttp.Handler())

	// API 라우트
	r.Route("/api/v1", func(r chi.Router) {
		handler.RegisterRoutes(r)
	})

	// HTTP 서버 생성
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// 고루틴에서 서버 시작
	go func() {
		log.Info(fmt.Sprintf("API 서버 시작됨 (포트: %s)", cfg.Server.Port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("서버 에러: " + err.Error())
		}
	}()

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Info("종료 신호 수신, 안전하게 종료 중...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("서버 종료 에러: " + err.Error())
	}

	log.Info("API 서버가 중지되었습니다")
}
