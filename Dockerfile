# Multi-stage Dockerfile para go-niceclip-render
FROM golang:1.22-alpine AS builder

WORKDIR /workspace
COPY go-niceclip-pkg ./go-niceclip-pkg
COPY go-niceclip-render ./go-niceclip-render

WORKDIR /workspace/go-niceclip-render
RUN go test ./... -v
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/go-niceclip-render ./cmd/render

FROM alpine:3.19
RUN apk add --no-cache ffmpeg fontconfig ttf-dejavu ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/go-niceclip-render /app/go-niceclip-render

EXPOSE 8001
ENTRYPOINT ["/app/go-niceclip-render"]

