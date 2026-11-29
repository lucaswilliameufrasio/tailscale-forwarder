# syntax=docker/dockerfile:1.7
FROM golang:1.27.4-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -o /bin/tailscale_fwdr -ldflags="-w -s" ./cmd/api
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -o /bin/migrate ./cmd/migrate

FROM gcr.io/distroless/base-debian13:nonroot

COPY --from=builder /bin/tailscale_fwdr /bin/tailscale_fwdr
COPY --from=builder /bin/migrate /bin/migrate
COPY --from=builder /src/database/migrations /migrations

ENV GOOSE_MIGRATION_DIR=/migrations

ENTRYPOINT ["/bin/tailscale_fwdr"]
