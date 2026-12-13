FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/api-gateway .

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=builder /out/api-gateway /usr/local/bin/api-gateway
USER app
EXPOSE 8090
ENTRYPOINT ["api-gateway"]
