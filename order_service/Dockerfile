# --- build stage ---
FROM golang:1.24-alpine AS builder

WORKDIR /src/order_service
COPY observability/ /src/observability/

# Cache dependencies first.
COPY order_service/go.mod order_service/go.sum ./
RUN go mod download

# Build the static binary.
COPY order_service/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/order-service ./cmd/app

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/analytics-service ./cmd/analytics

FROM alpine:3.20 AS analytics

RUN adduser -D -u 10001 app
COPY --from=builder /out/analytics-service /usr/local/bin/analytics-service
USER app
EXPOSE 8086
ENTRYPOINT ["analytics-service"]

# --- runtime stage ---
FROM alpine:3.20 AS orders

RUN adduser -D -u 10001 app

COPY --from=builder /out/order-service /usr/local/bin/order-service

USER app

EXPOSE 8080

ENTRYPOINT ["order-service"]