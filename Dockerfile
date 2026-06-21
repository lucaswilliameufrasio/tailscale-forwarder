# syntax=docker/dockerfile:1.7
FROM golang:1.26.4-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

RUN apk add --no-cache curl && \
    curl -fsSL \
      https://raw.githubusercontent.com/pressly/goose/master/install.sh | \
      GOOSE_INSTALL=/src/.goose sh -s v3.27.1

COPY . .

RUN mkdir -p /var/lib/tailscale && chown 65532:65532 /var/lib/tailscale

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/tailscale_fwdr -ldflags="-w -s" ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/migrate ./cmd/migrate

FROM gcr.io/distroless/base-debian13:nonroot

COPY --chown=65532:65532 --from=builder /var/lib/tailscale /var/lib/tailscale
COPY --from=builder /bin/tailscale_fwdr /bin/tailscale_fwdr
COPY --from=builder /bin/migrate /bin/migrate
COPY --from=builder /src/database/migrations /migrations

ENV GOOSE_MIGRATION_DIR=/migrations

ENTRYPOINT ["/bin/tailscale_fwdr"]
