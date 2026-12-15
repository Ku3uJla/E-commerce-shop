# --- build stage ---
FROM golang:1.24-alpine AS builder

WORKDIR /src/notification_service
COPY observability/ /src/observability/

# Cache dependencies first.
COPY notification_service/go.mod notification_service/go.sum ./
RUN go mod download

# Build the static binary.
COPY notification_service/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/notification-service ./cmd/app

# --- runtime stage ---
FROM alpine:3.20

RUN adduser -D -u 10001 app

COPY --from=builder /out/notification-service /usr/local/bin/notification-service

USER app

EXPOSE 8084

ENTRYPOINT ["notification-service"]