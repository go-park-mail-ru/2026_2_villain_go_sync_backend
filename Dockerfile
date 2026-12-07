FROM golang:1.26-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -o /out/service "./cmd/${SERVICE}" && \
    CGO_ENABLED=0 go build -trimpath -o /out/healthcheck ./cmd/healthcheck

FROM golang:1.26-alpine AS migrate-builder
RUN CGO_ENABLED=0 GOBIN=/out go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

FROM postgres:17-alpine AS migrations
COPY --from=migrate-builder /out/migrate /usr/local/bin/migrate
COPY db/migrations /migrations
ENTRYPOINT ["/bin/sh", "-ec"]
CMD ["migrate -path /migrations -database 'postgres://postgres:5432?sslmode=disable' up"]

FROM alpine:3.22 AS service
COPY --from=builder /out/service /usr/local/bin/service
COPY --from=builder /out/healthcheck /usr/local/bin/healthcheck
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/service"]
