.PHONY: build test test-unit test-integration vet migrate-up migrate-down dev api-test minio-up minio-down docker-build docker-up docker-down docker-logs docker-migrate docker-admin

build:
	go build -o bin/server ./cmd/server
	go build -o bin/worker ./cmd/worker
	go build -o bin/migrate ./cmd/migrate
	go build -o bin/initadmin ./cmd/initadmin

test: test-unit test-integration

test-unit:
	go test ./...

test-integration:
	TEST_DATABASE_URL=postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable \
	TEST_REDIS_ADDR=localhost:6379 \
	go test -tags=integration ./...

vet:
	go vet ./...

migrate-up:
	go run ./cmd/migrate

migrate-down:
	go run ./cmd/migrate -down

dev:
	go run ./cmd/server

admin-user:
	go run ./cmd/initadmin

api-test:
	./scripts/api_test.sh

minio-up:
	docker compose -f deploy/docker/minio-compose.yml up -d

minio-down:
	docker compose -f deploy/docker/minio-compose.yml down

docker-build:
	docker compose build

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f

docker-migrate:
	docker compose run --rm migrate

docker-admin:
	docker compose --profile tools run --rm initadmin
