# Build the gemini-pseudostream plugin as a C-ABI shared library (CGO required).
GOOS   ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)
EXT    := $(if $(filter darwin,$(GOOS)),dylib,$(if $(filter windows,$(GOOS)),dll,so))
OUT    ?= build/gemini-pseudostream.$(EXT)

.PHONY: build test vet clean
build:
	CGO_ENABLED=1 go build -buildmode=c-shared -o $(OUT) .

test:
	CGO_ENABLED=0 go test -v ./internal/...

vet:
	CGO_ENABLED=0 go vet ./internal/...

clean:
	rm -rf build
