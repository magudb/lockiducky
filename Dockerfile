# Multi-stage Dockerfile for LockiDucky

# Build stage
FROM golang:1.22-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git make

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo 'dev') -X main.commit=$(git rev-parse --short HEAD 2>/dev/null || echo 'unknown') -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o lockiducky .

# Runtime stage
FROM alpine:latest

# Install runtime dependencies
RUN apk --no-cache add \
    ca-certificates \
    bluez \
    dbus \
    && rm -rf /var/cache/apk/*

# Create non-root user
RUN addgroup -g 1001 lockiducky && \
    adduser -D -u 1001 -G lockiducky lockiducky

# Create directories
RUN mkdir -p /etc/lockiducky /home/lockiducky/.config/lockiducky && \
    chown -R lockiducky:lockiducky /home/lockiducky

# Copy binary from builder stage
COPY --from=builder /app/lockiducky /usr/local/bin/lockiducky

# Copy configuration
COPY configs/default.yaml /etc/lockiducky/config.yaml

# Copy scripts
COPY scripts/ /usr/share/lockiducky/scripts/
RUN chmod +x /usr/share/lockiducky/scripts/*.sh

# Set user
USER lockiducky

# Set working directory
WORKDIR /home/lockiducky

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD lockiducky status >/dev/null || exit 1

# Expose any ports if needed (none for this application)
# EXPOSE 8080

# Default command
CMD ["lockiducky", "daemon", "--verbose"]

# Labels
LABEL maintainer="LockiDucky Maintainers <maintainers@lockiducky.dev>"
LABEL org.opencontainers.image.title="LockiDucky"
LABEL org.opencontainers.image.description="RSSI-based computer lock/unlock tool using iPhone proximity detection"
LABEL org.opencontainers.image.url="https://github.com/user/lockiducky"
LABEL org.opencontainers.image.source="https://github.com/user/lockiducky"
LABEL org.opencontainers.image.vendor="LockiDucky"
LABEL org.opencontainers.image.licenses="MIT"