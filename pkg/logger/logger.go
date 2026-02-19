package logger

import (
	"context"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type contextKey string

const (
	traceIDKey contextKey = "trace_id"
	jobIDKey   contextKey = "job_id"
)

// Logger는 컨텍스트 인식 구조화 로깅을 위한 zap.Logger 래퍼입니다.
type Logger struct {
	*zap.Logger
}

// New는 새로운 구조화된 Logger를 생성합니다.
// 운영 환경에서는 JSON 인코딩을 사용하고, 그렇지 않으면 콘솔 인코딩을 사용합니다.
func New() *Logger {
	var cfg zap.Config

	if os.Getenv("ENV") == "production" {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	l, err := cfg.Build(zap.AddCallerSkip(1))
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}

	return &Logger{Logger: l}
}

// WithTraceID는 컨텍스트에 trace_id를 추가합니다.
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

// WithJobID는 컨텍스트에 job_id를 추가합니다.
func WithJobID(ctx context.Context, jobID string) context.Context {
	return context.WithValue(ctx, jobIDKey, jobID)
}

// TraceIDFromContext는 컨텍스트에서 trace_id를 추출합니다.
func TraceIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(traceIDKey).(string); ok {
		return v
	}
	return ""
}

// JobIDFromContext는 컨텍스트에서 job_id를 추출합니다.
func JobIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(jobIDKey).(string); ok {
		return v
	}
	return ""
}

// Ctx는 컨텍스트의 trace_id와 job_id로 강화된 로거를 반환합니다.
func (l *Logger) Ctx(ctx context.Context) *zap.Logger {
	fields := make([]zap.Field, 0, 2)

	if traceID := TraceIDFromContext(ctx); traceID != "" {
		fields = append(fields, zap.String("trace_id", traceID))
	}
	if jobID := JobIDFromContext(ctx); jobID != "" {
		fields = append(fields, zap.String("job_id", jobID))
	}

	return l.Logger.With(fields...)
}

// Info는 컨텍스트 필드와 함께 정보 로그를 기록합니다.
func (l *Logger) InfoCtx(ctx context.Context, msg string, fields ...zap.Field) {
	l.Ctx(ctx).Info(msg, fields...)
}

// Error는 컨텍스트 필드와 함께 에러 로그를 기록합니다.
func (l *Logger) ErrorCtx(ctx context.Context, msg string, fields ...zap.Field) {
	l.Ctx(ctx).Error(msg, fields...)
}

// Warn은 컨텍스트 필드와 함께 경고 로그를 기록합니다.
func (l *Logger) WarnCtx(ctx context.Context, msg string, fields ...zap.Field) {
	l.Ctx(ctx).Warn(msg, fields...)
}
