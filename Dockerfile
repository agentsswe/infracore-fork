FROM golang:1.25-alpine AS builder

WORKDIR /infracore

RUN apk add --no-cache make git

RUN --mount=type=secret,id=GH_TOKEN git config --global url."https://x-access-token:$(cat /run/secrets/GH_TOKEN)@github.com/infradohq/".insteadOf "https://github.com/infradohq/"

# Cache Go modules
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy source code
COPY . .

# Build with cache mounts for faster builds
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make build

FROM alpine:latest

WORKDIR /

COPY --from=builder /infracore/infracore .
COPY config.yaml .

ENTRYPOINT [ "./infracore" ]
