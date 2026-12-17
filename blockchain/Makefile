.PHONY: tidy fmt vet lint test test-integration cover build keygen up down logs reset e2e demo prod-build prod-up prod-down prod-logs prod-certbot

TEST_DATABASE_URL ?= postgres://chain:chain@localhost:5432/chain_test?sslmode=disable
API_URL ?= http://localhost:8080
MOCKBANK_URL ?= http://localhost:8090

tidy:
	go mod tidy

fmt:
	gofmt -s -w .

vet:
	go vet ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "WARNING: golangci-lint not found, skipping lint"; \
	fi

test:
	go test -race -count=1 ./...

test-integration:
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 -tags=integration ./...

cover:
	go test -race -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

build:
	mkdir -p bin
	go build -o bin/ ./cmd/...

keygen:
	go run ./cmd/keygen -deterministic -out deployments

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f

reset:
	docker compose down -v

e2e:
	docker compose up -d --build
	./scripts/wait-healthy.sh
	API_URL="$(API_URL)" MOCKBANK_URL="$(MOCKBANK_URL)" go test -v -count=1 -tags=e2e ./test/e2e/...

demo:
	./scripts/demo.sh

prod-build:
	docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod build

prod-up:
	docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod up -d --build

prod-down:
	docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod down

prod-logs:
	docker compose -f docker-compose.prod.yml --env-file deployments/prod/.env.prod logs -f

prod-certbot:
	./scripts/init-certbot.sh
