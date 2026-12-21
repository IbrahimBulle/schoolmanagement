# Build stage
FROM golang:1.27 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o server ./cmd

# Runtime stage: the postgres image provides pg_dump and pg_restore for backups.
FROM postgres:17-alpine

WORKDIR /app

COPY --from=builder /app/server .
RUN mkdir -p /app/backups

EXPOSE 8080

CMD ["./server"]
