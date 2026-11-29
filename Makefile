SERVICES := auth vacancy seeker application gateway healthcheck
SERVICE_COMMANDS := $(addprefix ./cmd/,$(SERVICES))

COMPOSE_ENV_FILE ?= /dev/null
COMPOSE ?= docker compose --env-file "$(COMPOSE_ENV_FILE)"

.PHONY: run build test test-all coverage lint fmt docker-up docker-down docker-stop docker-logs migrate-up migrate-down migrate-version proto-tools proto

run: docker-up

build:
	mkdir -p bin
	go build -o bin/ $(SERVICE_COMMANDS)

test:
	go test ./...

test-all: test

coverage:
	go test ./... -coverpkg=./... -coverprofile=coverage.out
	awk 'NR==1 || ($$1 !~ /\/mock_[^/]*\.go:/ && $$1 !~ /\/gen\/go\//)' coverage.out > coverage_filtered.out
	go tool cover -func=coverage_filtered.out | grep total

lint:
	go vet ./...

fmt:
	gofmt -w .

docker-up:
	$(COMPOSE) up -d --build --wait

docker-down:
	$(COMPOSE) down

docker-stop:
	$(COMPOSE) stop

docker-logs:
	$(COMPOSE) logs -f gateway auth vacancy seeker application

MIGRATE := $(shell go env GOPATH)/bin/migrate
DATABASE_URL ?= postgres://villain@127.0.0.1:5432/villain?sslmode=disable

migrate-up:
	$(COMPOSE) up -d --build --wait migrate

migrate-down:
	$(MIGRATE) -path db/migrations -database "$(DATABASE_URL)" down 1

migrate-version:
	$(MIGRATE) -path db/migrations -database "$(DATABASE_URL)" version

PROTO_DIR := api/proto
PROTO_OUT := gen/go
PROTO_FILES := $(shell find $(PROTO_DIR) -name '*.proto')
export PATH := $(shell go env GOPATH)/bin:$(PATH)

proto-tools:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2

proto:
	mkdir -p $(PROTO_OUT)
	protoc \
 		-I $(PROTO_DIR) \
 		--go_out=$(PROTO_OUT) \
 		--go_opt=paths=source_relative \
 		--go-grpc_out=$(PROTO_OUT) \
 		--go-grpc_opt=paths=source_relative \
 		$(PROTO_FILES)
