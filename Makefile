# Sea Level: common tasks. Standard library only; needs Go 1.27+.
PORT ?= 8090

.PHONY: run test check build

run: ## Run locally at http://localhost:$(PORT)
	PORT=$(PORT) go run ./cmd/server

test: ## Run all tests
	go test ./...

check: ## Format check, vet and tests
	@out="$$(gofmt -l cmd internal)"; if [ -n "$$out" ]; then echo "needs gofmt:"; echo "$$out"; exit 1; fi
	go vet ./...
	go test ./...

build: ## Static binary in bin/sealevel
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/sealevel ./cmd/server
