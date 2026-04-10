.PHONY: run tidy test
run:
	go run ./cmd/server

tidy:
	go mod tidy

test:
	go test ./...
