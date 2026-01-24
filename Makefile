.PHONY: test lint build clean ci tools

# Install tools using go get -tool
tools:
	go get -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

# Run tests
test:
	go test -v ./...

# Run linter using go tool
lint:
	go tool golangci-lint run ./...

# Build all binaries
build:
	mkdir -p bin
	go build -o bin/tippecanoe ./cmd/tippecanoe
	go build -o bin/tippecanoe-decode ./cmd/tippecanoe-decode
	go build -o bin/tippecanoe-enumerate ./cmd/tippecanoe-enumerate
	go build -o bin/tile-join ./cmd/tile-join
	go build -o bin/tippecanoe-overzoom ./cmd/tippecanoe-overzoom

# Build only tippecanoe-decode for initial testing
build-decode:
	mkdir -p bin
	go build -o bin/tippecanoe-decode ./cmd/tippecanoe-decode

# Clean build artifacts
clean:
	rm -rf bin/

# Run Golden Tests only
test-golden:
	go test -v -run TestGolden ./...

# CI: lint and test
ci: lint test
