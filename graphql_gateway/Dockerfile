# --- build stage ---
FROM golang:1.24-alpine AS builder

WORKDIR /src/graphql_gateway
COPY observability/ /src/observability/

# Cache dependencies first.
COPY graphql_gateway/go.mod graphql_gateway/go.sum ./
RUN go mod download

# Build the static binary.
COPY graphql_gateway/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/graphql-gateway ./cmd/app

# --- runtime stage ---
FROM alpine:3.20

RUN adduser -D -u 10001 app

COPY --from=builder /out/graphql-gateway /usr/local/bin/graphql-gateway

USER app

EXPOSE 4000

ENTRYPOINT ["graphql-gateway"]