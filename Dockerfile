# Multi-stage Dockerfile para go-niceclip-render
FROM golang:1.27-alpine AS builder

WORKDIR /workspace
COPY go-niceclip-pkg ./go-niceclip-pkg
COPY go-niceclip-render ./go-niceclip-render

WORKDIR /workspace/go-niceclip-render
RUN go test ./... -v
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/go-niceclip-render ./cmd/render

FROM alpine:3.25
RUN apk upgrade --no-cache && \
    apk add --no-cache ffmpeg fontconfig ttf-dejavu ca-certificates tzdata && \
    addgroup -g 10001 -S niceclip && \
    adduser -u 10001 -S niceclip -G niceclip
WORKDIR /app
COPY --from=builder --chown=niceclip:niceclip /out/go-niceclip-render /app/go-niceclip-render
RUN mkdir -p /app/data && chown -R niceclip:niceclip /app

USER niceclip
EXPOSE 8001
ENTRYPOINT ["/app/go-niceclip-render"]

