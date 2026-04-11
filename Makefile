.PHONY: run tidy test deps
deps:
	docker compose up -d

run:
	go run ./cmd/server

tidy:
	go mod tidy

test:
	go test ./...
