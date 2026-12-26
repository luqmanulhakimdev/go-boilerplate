# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app
RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /bin/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /bin/migrate ./cmd/migrate

# Runtime stage
FROM alpine:3.21

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 appuser

COPY --from=builder /bin/api /app/api
COPY --from=builder /bin/migrate /app/migrate
COPY --from=builder /app/configs/config.yaml /app/configs/config.yaml

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/api"]
