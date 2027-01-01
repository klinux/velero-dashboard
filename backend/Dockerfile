FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

ARG TARGETARCH

RUN apk add --no-cache git ca-certificates

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /velero-dashboard ./cmd/server
# Writable directory for the SQLite store (the distroless image has no shell)
RUN mkdir -p /data

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /velero-dashboard /velero-dashboard
COPY --from=builder --chown=65532:65532 /data /data

# SQLite storage (used outside Kubernetes); mount a volume here to persist it.
ENV CLUSTER_DB_PATH=/data/clusters.db
WORKDIR /data

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/velero-dashboard"]
