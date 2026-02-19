package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/gosync/pkg/logger"
)

type contextKeyType string

const requestIDHeader = "X-Request-ID"
const requestIDCtxKey contextKeyType = "request_id"

// RequestID는 고유한 요청 ID를 생성하거나 추출하여 컨텍스트를 통해 전파합니다.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get(requestIDHeader)
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// 다운스트림 사용을 위해 컨텍스트에 trace_id 설정
		ctx := logger.WithTraceID(r.Context(), requestID)
		ctx = context.WithValue(ctx, requestIDCtxKey, requestID)

		// 응답 헤더에 설정
		w.Header().Set(requestIDHeader, requestID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetRequestID는 컨텍스트에서 요청 ID를 추출합니다.
func GetRequestID(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDCtxKey).(string); ok {
		return v
	}
	return ""
}
