package middleware

import (
	"encoding/json"
	"io"
	"net/http"
)

// MaxBodySize는 허용되는 최대 요청 바디 크기입니다 (1MB).
const MaxBodySize = 1 << 20

// ValidationError는 JSON 유효성 검사 에러 응답을 나타냅니다.
type ValidationError struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

// ValidateJSON은 JSON 요청 바디를 읽고 검증합니다.
// 최대 바디 크기를 강제하고 파싱된 바디를 반환합니다.
func ValidateJSON(r *http.Request, dst interface{}) error {
	// 바디 크기 제한
	r.Body = http.MaxBytesReader(nil, r.Body, MaxBodySize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return err
	}

	// 바디에 추가적인 JSON 데이터가 없는지 확인
	if decoder.More() {
		return io.ErrUnexpectedEOF
	}

	return nil
}

// RespondJSON은 주어진 상태 코드와 함께 JSON 응답을 작성합니다.
func RespondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		json.NewEncoder(w).Encode(data)
	}
}

// RespondError는 JSON 에러 응답을 작성합니다.
func RespondError(w http.ResponseWriter, status int, message string) {
	RespondJSON(w, status, ValidationError{Error: message})
}
