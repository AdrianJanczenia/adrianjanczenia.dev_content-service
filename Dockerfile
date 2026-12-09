FROM golang:1.27.3-alpine3.24 AS builder
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o content-service ./main.go

FROM alpine:3.24
RUN apk add --no-cache ca-certificates tzdata
RUN adduser -D -g '' appuser
WORKDIR /app
COPY --from=builder /app/content-service .
COPY --from=builder /app/config ./config
COPY --from=builder /app/content ./content
USER appuser
CMD ["./content-service"]
