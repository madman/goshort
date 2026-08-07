.PHONY: all generate gen-api tidy test test-unit test-integration test-all vet fmt docker-up docker-down docker-volume

all: generate tidy test

## generate: Run code generators across the project
generate:
	go generate ./...

## gen-api: Run OpenAPI HTTP server code generation using ogen
gen-api:
	go run github.com/ogen-go/ogen/cmd/ogen --target internal/httpapi/gen --clean api/openapi.yaml

## tidy: Download dependencies and clean up go.mod / go.sum
tidy:
	go mod tidy

## test: Run fast unit tests (alias for test-unit)
test: test-unit

## test-unit: Run fast unit tests without external infrastructure dependencies
test-unit:
	go test -race ./...

## test-integration: Run integration tests requiring external infrastructure (MongoDB, etc.)
test-integration:
	go test -race -tags=integration -run Integration ./...

## test-all: Run all unit and integration tests
test-all:
	go test -race -tags=integration ./...

## vet: Run go vet for static analysis
vet:
	go vet ./...

## fmt: Format all Go files
fmt:
	go fmt ./...

## docker-up: Start background infrastructure containers via docker-compose
docker-up:
	docker-compose up -d

## docker-down: Stop background infrastructure containers
docker-down:
	docker-compose down

## docker-volume: Explicitly create persistent Docker volume for MongoDB
docker-volume:
	docker volume create goshort_mongodb_data


