.PHONY: run test cover lint build docker-up docker-down

run:
	go run ./cmd/api

test:
	go test -race ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

lint:
	golangci-lint run

build:
	CGO_ENABLED=0 go build -trimpath -o bin/api ./cmd/api

docker-up:
	docker compose up --build

docker-down:
	docker compose down
