PKG      := github.com/sjoerdsantema/lieuwe/internal/buildinfo
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

.PHONY: build fmt-check vet install snapshot release

build:
	CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o bin/lieuwe .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

install:
	CGO_ENABLED=0 go install -ldflags '$(LDFLAGS)' .

# Local release build without publishing anything; artifacts go to dist/.
# HOMEBREW_TAP_GITHUB_TOKEN gets a placeholder because the cask template needs it.
snapshot:
	HOMEBREW_TAP_GITHUB_TOKEN=$${HOMEBREW_TAP_GITHUB_TOKEN:-snapshot} goreleaser release --snapshot --clean

# Real release, run manually by the maintainer (see RELEASING.md). Needs a pushed
# vX.Y.Z tag on HEAD, GITHUB_TOKEN (lieuwe repo) and HOMEBREW_TAP_GITHUB_TOKEN (homebrew-tap).
release:
	@test -n "$$GITHUB_TOKEN" || { echo "GITHUB_TOKEN is not set"; exit 1; }
	@test -n "$$HOMEBREW_TAP_GITHUB_TOKEN" || { echo "HOMEBREW_TAP_GITHUB_TOKEN is not set"; exit 1; }
	goreleaser release --clean
