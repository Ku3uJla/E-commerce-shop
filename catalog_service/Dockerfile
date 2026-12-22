# --- build stage ---
FROM golang:1.24-alpine AS builder

WORKDIR /src/catalog_service
COPY observability/ /src/observability/

# Cache dependencies first.
COPY catalog_service/go.mod catalog_service/go.sum ./
RUN go mod download

# Build the static binary.
COPY catalog_service/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/catalog-service ./cmd/app

# --- runtime stage ---
FROM alpine:3.20

RUN adduser -D -u 10001 app

COPY --from=builder /out/catalog-service /usr/local/bin/catalog-service

USER app

EXPOSE 8080

ENTRYPOINT ["catalog-service"]