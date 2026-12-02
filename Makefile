GOVULNCHECK_VERSION = v1.1.4

.PHONY: all lint test integration-test vuln build image

all: lint test build

lint:
	golangci-lint run ./...

test:
	go test -race -cover ./...

# Needs a PostgreSQL server: YABE_TEST_DATABASE_URL=postgres://user:pass@host:5432/db?sslmode=disable
integration-test:
	go test -race -tags integration ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o yabe ./cmd/yabe

image:
	docker build -t yabe:dev .
