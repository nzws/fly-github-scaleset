# syntax=docker/dockerfile:1

# Build stage
FROM golang:1 AS builder

# Install build dependencies (Debian-based)
RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    ca-certificates \
    tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build

# Copy go mod files first for better caching
COPY go.mod go.sum ./

# Download dependencies with cache mount for faster rebuilds
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy source code
COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build \
    -ldflags="-s -w" \
    -trimpath \
    -o /app/controller \
    ./cmd/controller

# Final stage - use distroless for minimal attack surface
FROM gcr.io/distroless/static-debian12:nonroot

# Copy CA certificates and timezone data from builder
COPY --from=builder --chown=nonroot:nonroot /app/controller /app/controller

USER nonroot:nonroot

# Set working directory
WORKDIR /app

ENTRYPOINT ["/app/controller"]
