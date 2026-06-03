.PHONY: build install run test vet fmt release

BINARY := actual-tui
CMD     := ./cmd/actual-tui

# Build the binary into the repo root.
build:
	go build -o $(BINARY) $(CMD)

# Install the binary to $GOPATH/bin (or $GOBIN).
install:
	go install $(CMD)

# Run directly from source (no build step required).
run:
	go run $(CMD)

# Run all tests.
test:
	go test ./...

# Run go vet on all packages.
vet:
	go vet ./...

# Format all Go source files.
fmt:
	gofmt -w .

# Cut a release.
# Usage: make release VERSION=v0.2.0
#
# Steps performed:
#   1. Verify the working tree is clean.
#   2. Tag the commit with the given version.
#   3. Push the tag to origin (triggers any CI release workflow).
#
# After pushing the tag, go install github.com/B-E-L-E-N-Cluster/actual-tui/cmd/actual-tui@VERSION
# will resolve to this exact release.
release:
	@if [ -z "$(VERSION)" ]; then echo "Usage: make release VERSION=vX.Y.Z"; exit 1; fi
	@if [ -n "$$(git status --porcelain)" ]; then echo "Working tree is dirty — commit or stash changes first"; exit 1; fi
	git tag -a $(VERSION) -m "Release $(VERSION)"
	git push origin $(VERSION)
	@echo "Released $(VERSION). Install with:"
	@echo "  go install github.com/B-E-L-E-N-Cluster/actual-tui/cmd/actual-tui@$(VERSION)"
