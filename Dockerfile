# ============================================
# Builder stage
# ============================================
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /build

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build API binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-w -s" -o /build/api ./cmd/api

# Build Worker binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-w -s" -o /build/worker ./cmd/worker

# ============================================
# API runtime stage (distroless)
# ============================================
FROM gcr.io/distroless/static:nonroot AS api

COPY --from=builder /build/api /app/api
COPY --from=builder /build/migrations /app/migrations

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/app/api"]

# ============================================
# Worker runtime stage (distroless)
# ============================================
FROM gcr.io/distroless/static:nonroot AS worker

COPY --from=builder /build/worker /app/worker

USER nonroot:nonroot

ENTRYPOINT ["/app/worker"]
