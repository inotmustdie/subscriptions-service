FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o /subscriptions-service ./cmd/api

FROM alpine:3.22

WORKDIR /app

COPY --from=builder /subscriptions-service /app/subscriptions-service
COPY --from=builder /app/migrations /app/migrations
COPY --from=builder /app/internal/httpapi/swagger /app/swagger

EXPOSE 8080

CMD ["/app/subscriptions-service"]
