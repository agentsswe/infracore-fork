PROJECT_NAME := infracore
PKG := "github.com/infradohq/$(PROJECT_NAME)"
LINTER = golangci-lint
LINTER_VERSION = 2.6.2
CURRENT_LINTER_VERSION := $(shell golangci-lint version 2>/dev/null | awk '{ print $$4 }')

BUILD_TIME := $(shell LANG=en_US date +"%F")
COMMIT := $(shell git rev-parse --short HEAD)
VERSION ?= $(shell git describe --tags ${COMMIT} 2>/dev/null | cut -c2-)
VERSION := $(or $(VERSION),dev)
LD_FLAGS ?=
LD_FLAGS += -X main.Version=$(VERSION)
LD_FLAGS += -X main.Revision=$(COMMIT)
LD_FLAGS += -X main.BuildDate=$(BUILD_TIME)

.PHONY: all dep lint build unused swagger

all: dep build

dep: ## Get the dependencies
	@go mod tidy

lintdeps: ## golangci-lint dependencies
ifneq ($(CURRENT_LINTER_VERSION), $(LINTER_VERSION))
	@curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(shell go env GOPATH)/bin v$(LINTER_VERSION)
endif

lint: lintdeps ## to lint the files
	$(LINTER) run --config=.golangci.yml ./...

swagger: ## Generate swagger documentation
	@echo ">> generating swagger documentation"
	@go install github.com/swaggo/swag/cmd/swag@latest
	@swag init -g internal/handler/doc.go -o docs --parseDependency --parseInternal

build: ## Build the binary file
	@go build -v -ldflags="$(LD_FLAGS)" $(PKG)/cmd/$(PROJECT_NAME)

test:
	@go test -v -cover -race ./...

unused: dep
	@echo ">> running check for unused/missing packages in go.mod"
	@git diff --exit-code -- go.sum go.mod
