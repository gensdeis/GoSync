# GoSync – 분산 처리 플랫폼

Go 기반의 분산 작업 처리 플랫폼입니다. Redis Stream을 이용한 큐 관리, PostgreSQL을 이용한 상태 지속성(Persistence), 그리고 장애 복구 기능을 갖춘 Worker Pool을 제공합니다.

## 아키텍처

![Architecture](./docs/architecture.svg)

### Clean Architecture 계층 구조

```
cmd/                    → 진입점 (DI 조립)
  api/main.go           → Graceful shutdown이 적용된 API 서버
  worker/main.go        → 장애 복구 기능을 포함한 Worker

internal/
  domain/               → 엔티티 & 인터페이스 (외부 의존성 없음)
  usecase/              → 비즈니스 로직 (도메인 인터페이스에만 의존)
  repository/           → PostgreSQL 구현체
  queue/                → Redis Stream 구현체
  worker/               → Worker pool, Processor, Recovery 로직
  app/                  → HTTP 핸들러
  config/               → 환경변수 기반 설정 로드
  infra/                → 데이터베이스 & Redis 연결

pkg/
  logger/               → 구조화된 로깅 (zap)
  metrics/              → Prometheus 메트릭 계측
  middleware/           → HTTP 미들웨어 (RequestID, Metrics, Validation)
```

## 주요 기능

| 기능 | 구현 방식 |
|---|---|
| **동시성 처리** | 설정 가능한 Goroutine Worker Pool + 채널 기반 작업 분배 |
| **Retry 전략** | Exponential Backoff (`2^retry × baseDelay`, 최대 60초) |
| **Dead Letter Queue** | 최대 재시도 횟수 초과 시 별도 스트림(`gosync:jobs:dead`)으로 이동 |
| **상태 추적** | 6단계 상태 머신: PENDING → PROCESSING → SUCCESS/FAILED → RETRYING → DEAD |
| **장애 복구** | Worker 시작 시 XPENDING/XCLAIM을 이용한 고아(Orphan) 작업 복구 |
| **Graceful Shutdown** | SIGTERM 수신 → 신규 작업 중단 → 진행 중 작업 완료 대기 → 종료 |
| **Context Propagation** | 핸들러 → 유즈케이스 → 리포지토리 → 큐 → 워커로 `trace_id` 전파 |
| **Observability** | Prometheus 메트릭 + `trace_id`가 포함된 구조화된 로깅 |
| **Docker/K8s** | Multi-stage Dockerfile, docker-compose, K8s HPA 지원 |
| **Clean Architecture** | 계층별 의존성 규칙 준수 (Domain → UseCase → Repo/Queue) |

## 빠른 시작 (Quick Start)

### 필수 요구사항
- Go 1.22+
- Docker & Docker Compose

### Docker Compose로 실행
```bash
cd deploy
docker-compose up --build
```

### API 사용법 (PowerShell)
```powershell
# 작업 생성
$body = @{
    payload = @{
        type = "default"
        data = @{ key = "value" }
    }
    max_retry = 3
} | ConvertTo-Json -Depth 3

Invoke-RestMethod -Method Post -Uri "http://localhost:8080/api/v1/jobs" `
    -ContentType "application/json" -Body $body

# ID로 작업 조회
$id = "JOB_ID_HERE"
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/jobs/$id"

# 상태별 작업 목록 조회
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/jobs?status=PENDING&limit=10"

# 작업 삭제
Invoke-RestMethod -Method Delete -Uri "http://localhost:8080/api/v1/jobs/$id"

# 헬스 체크
Invoke-RestMethod -Uri "http://localhost:8080/health"

# Prometheus 메트릭
Invoke-RestMethod -Uri "http://localhost:8080/metrics"
```

## 작업 상태 머신 (State Machine)

![Job State Machine](./docs/flow.svg)

## 재시도 정책 (Retry Policy)

| 파라미터 | 기본값 | 환경변수 |
|---|---|---|
| 최대 재시도 횟수 | 3 | `WORKER_MAX_RETRY` |
| 기본 지연 시간 | 1s | `WORKER_BASE_DELAY` |
| 최대 지연 시간 | 60s | `WORKER_MAX_DELAY` |
| 작업 타임아웃 | 30s | `WORKER_JOB_TIMEOUT` |

**Backoff 공식**: `delay = baseDelay × 2^(retryCount - 1)`

| 시도 횟수 | 지연 시간 |
|---|---|
| 1 | 1s |
| 2 | 2s |
| 3 | 4s |

## 장애 대응 시나리오

### 1. Worker 프로세스 강제 종료 (처리 도중)
- Redis Consumer Group이 XPENDING을 통해 처리 중인 메시지를 추적합니다.
- Worker 재시작 시 `recovery.RecoverPending()`이 실행되어 30초 이상지연된 고아 작업을 XCLAIM으로 가져옵니다.
- 해당 작업은 상태가 PENDING으로 초기화되어 재처리됩니다.

### 2. Redis 연결 불가
- 큐 작업 시 `ErrQueueUnavailable` 에러가 발생합니다.
- Worker는 1초 간격으로 재연결을 시도합니다.
- API는 큐 인큐 실패 시 DB 데이터를 롤백(삭제)하고 500 에러를 반환합니다.

### 3. PostgreSQL 다운
- 작업 상태 업데이트는 실패하지만, 비즈니스 로직 처리는 계속될 수 있습니다.
- Worker는 에러 로그를 남기고 다음 작업을 진행합니다 (결과적 일관성).
- API의 조회/생성 요청은 500 에러를 반환합니다.

### 4. 작업 처리 타임아웃
- 각 작업은 `context.WithTimeout` (기본 30초) 설정으로 실행됩니다.
- 타임아웃 발생 시 컨텍스트 취소 신호가 핸들러로 전파됩니다.
- 작업은 FAILED로 마킹되고 재시도 사이클에 진입합니다.

## 확장 전략 (Scaling Strategy)

### 수평 확장 (Horizontal Scaling)
- **Worker 인스턴스**: 각 인스턴스는 고유한 Consumer ID를 가지며 동일한 Consumer Group에 참여합니다.
- **API 인스턴스**: 상태가 없으므로(Stateless) 로드 밸런서 뒤에서 자유롭게 확장 가능합니다.
- **Docker Compose**: `deploy.replicas: 2` 설정으로 로컬에서 확장을 테스트합니다.
- **Kubernetes**: HPA를 통해 CPU 사용량(70%)에 따라 Worker Pod를 2~10개로 자동 조절합니다.

### 멱등성 (Idempotency)
- 모든 작업은 고유한 UUID를 가집니다.
- Worker의 복구 로직은 XCLAIM을 사용하여 중복 처리를 방지합니다.
- Redis Consumer Group은 메시지가 '적어도 한 번(at-least-once)' 전달되도록 보장하며, 애플리케이션 레벨에서 중복 방지를 처리해야 합니다.

## 트레이드오프 분석

| 결정 | 장점 | 단점 |
|---|---|---|
| **Redis Streams** (vs Kafka) | 설정이 간편하고 지연 시간이 낮음, Consumer Group 내장 | Kafka보다 데이터 내구성(durability)이 낮음, 단일 노드 병목 가능성 |
| **Goroutine Pool** (vs 작업당 Goroutine) | 동시성 제어 및 과부하 방지(Backpressure) 가능 | 고정된 풀 크기로 인해 리소스가 유휴 상태일 수 있음 |
| **Polling** (vs Pub/Sub) | 메시지 유실 없음, 안정적 | Push 방식보다 지연 시간이 발생할 수 있음 |
| **Distroless 이미지** | 보안성 높음, 이미지 크기 최소화 | 쉘(Shell)이 없어 디버깅이 어려움 |
| **Exponential Backoff** (vs 고정 지연) | "Thundering Herd" 문제 방지 | 일시적 오류 복구에 시간이 더 걸릴 수 있음 |

## 관측성 (Observability)

### Prometheus Metrics
| 메트릭 | 타입 | 설명 |
|---|---|---|
| `gosync_job_processed_total` | Counter | 상태별 처리된 작업 수 |
| `gosync_job_failed_total` | Counter | 원인별 실패한 작업 수 |
| `gosync_job_duration_seconds` | Histogram | 작업 처리 소요 시간 분포 |
| `gosync_job_retry_total` | Counter | 재시도 발생 총 횟수 |
| `gosync_job_dead_total` | Counter | DLQ로 이동된 작업 수 |
| `gosync_queue_depth` | Gauge | 현재 큐 대기열 길이 |
| `gosync_http_requests_total` | Counter | HTTP 요청 수 (메서드/경로/상태코드별) |
| `gosync_worker_active_count` | Gauge | 현재 작업 중인 Worker 수 |

### 구조화된 로깅 (Structured Logging)
모든 로그에는 다음 필드가 포함됩니다: `timestamp`, `level`, `trace_id`, `job_id`, `caller`

## 향후 개선 계획
- [ ] 작업 우선순위 레벨 (Priority Queue) 도입
- [ ] 웹 기반 대시보드 (작업 모니터링)
- [ ] 클라이언트별 속도 제한 (Rate Limiting)
- [ ] 분산 트레이싱 (OpenTelemetry) 연동
- [ ] Cron 스타일의 작업 스케줄링
- [ ] 작업 완료 시 웹훅(Webhook) 알림
- [ ] 서킷 브레이커 (Circuit Breaker) 도입
