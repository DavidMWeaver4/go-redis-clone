.PHONY: run build fmt fmt-check vet staticcheck gosec vulncheck test test-race test-race-cover clean check

run:
	go run ./cmd/server

build:
	go build -o bin/redis-clone ./cmd/server

fmt:
	gofmt -w .

fmt-check:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then \
		echo "The following files are not formatted:"; \
		echo "$$files"; \
		exit 1; \
	fi

vet:
	go vet ./...

staticcheck:
	staticcheck ./...

gosec:
	gosec -exclude-generated ./...

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

test:
	go test ./...

test-race:
	go test -race ./...

test-race-cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

clean:
	rm -rf bin coverage.out

check: fmt-check vet staticcheck gosec vulncheck test-race
