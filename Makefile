# The steps that build a Release. The release workflow runs `make release`;
# run it locally to check a Release would build.

WASM ?= module.wasm

.PHONY: release test build check

# release tests the Module (which checks its manifest), builds the .wasm, and
# checks the manifest of the .wasm itself.
release:
	$(MAKE) test
	$(MAKE) build
	$(MAKE) check

test:
	go vet ./...
	go test ./...

build:
	tinygo build -target=wasip1 -buildmode=c-shared -scheduler=none -no-debug -o $(WASM) .

check:
	go tool puffsy check $(WASM)
