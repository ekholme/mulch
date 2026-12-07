# Development tasks for mulch. Run `just` to list them.

sample := "testdata/garden/content"

# List the recipes
default:
    @just --list --unsorted

# Build the mulch binary into ./mulch
build:
    go build -o mulch .

# Run all tests, or pass go test arguments: `just test -run TestGolden ./internal/garden`
test *args="./...":
    go test {{ args }}

# Rewrite testdata/expected from the current output (review the diff afterwards)
golden:
    go test ./internal/garden -run TestGolden -update
    git status --short testdata/expected

# Format all Go code
fmt:
    gofmt -w .

# Fail if any Go file is not gofmt-formatted
fmt-check:
    @test -z "$(gofmt -l .)" || { echo "not gofmt-formatted:"; gofmt -l .; exit 1; }

# Run go vet
vet:
    go vet ./...

# Everything CI should run: formatting, vet, and tests
check: fmt-check vet
    go test -count=1 ./...

# Build the sample garden into ./public (extra flags pass through, e.g. --drafts)
sample *flags:
    go run . build --content {{ sample }} --out public {{ flags }}

# Build and preview the sample garden at http://localhost:<port>
serve port="8080" *flags:
    go run . serve --content {{ sample }} --out public --port {{ port }} {{ flags }}

# Install mulch into ~/.local/bin, which (unlike a version manager's GOBIN) survives Go upgrades
install:
    GOBIN="$HOME/.local/bin" go install .

# Remove the binary and built output
clean:
    rm -rf mulch public
