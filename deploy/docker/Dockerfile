# Build stage
FROM golang:1.25-bookworm AS builder

# Install build dependencies for CGO
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy go mod files first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary (CGO required for DuckDB)
RUN go build -o ducklingaling ./cmd/ducklingaling

# Binary export stage - use with: docker build --target binary --output bin .
FROM scratch AS binary
COPY --from=builder /app/ducklingaling /ducklingaling

# Runtime stage
FROM debian:bookworm-slim

# Install CA certificates for HTTPS, curl for healthcheck, and other runtime dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/ducklingaling /usr/local/bin/ducklingaling

# Copy entrypoint script
COPY deploy/docker/docker-entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

# Create data directory
RUN mkdir -p /app/data

# Default port for PostgreSQL wire protocol
EXPOSE 5432
# Default port for admin UI
EXPOSE 8080

# Health check - hits the /health endpoint on admin port
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:8080/health || exit 1

# Run the server via entrypoint
ENTRYPOINT ["docker-entrypoint.sh"]
CMD []
