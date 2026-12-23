# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /bot ./cmd/bot

# Runtime stage
FROM python:3.12-alpine

# ffmpeg включает ffprobe; nodejs нужен современному yt-dlp для YouTube
RUN apk add --no-cache ffmpeg ca-certificates nodejs \
    && pip install --no-cache-dir -U yt-dlp \
    && adduser -D -u 10001 botuser \
    && mkdir -p /tmp/downloads \
    && chown botuser:botuser /tmp/downloads

WORKDIR /app
COPY --from=builder /bot /app/bot

USER botuser

CMD ["/app/bot"]