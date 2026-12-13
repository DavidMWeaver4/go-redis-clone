.PHONY: run build fmt fmt-check vet staticcheck test test-race test-race-cover clean check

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

test:
	go test ./...

test-race:
	go test -race ./...

test-race-cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

clean:
	rm -rf bin coverage.out

check: fmt-check vet staticcheck test-race
