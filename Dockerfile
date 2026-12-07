# ---------- Stage 1: build ----------
FROM golang:1.26-alpine AS builder

WORKDIR /src

# Cache dependencies; only re-downloaded when go.mod/go.sum change
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary (no cgo) so it runs on a minimal base image
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/phoenix ./src/cmd/application

# ---------- Stage 2: runtime ----------
FROM alpine:3.22

# CA certs for outbound HTTPS, tzdata for Asia/Singapore
RUN apk add --no-cache ca-certificates tzdata \
    && ln -sf /usr/share/zoneinfo/Asia/Singapore /etc/localtime \
    && echo "Asia/Singapore" > /etc/timezone \
    && addgroup -S app && adduser -S -G app app

ENV TZ=Asia/Singapore

WORKDIR /app
COPY --from=builder /out/phoenix /app/phoenix

# App writes logs to ./log (LOG_DIRECTORY), so /app must be writable
RUN mkdir -p /app/log && chown -R app:app /app
USER app

ENTRYPOINT ["/app/phoenix"]
