.PHONY: help build install clean lint fmt test

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

build: ## Build binary
	go build -o claude-board .

install: ## Install to GOPATH/bin
	go install .

clean: ## Remove built binary
	rm -f claude-board

lint: ## Run linters
	golangci-lint run ./...

fmt: ## Format code
	goimports -w . && go fmt ./...

test: ## Run tests
	go test -v -race -count=1 ./...
