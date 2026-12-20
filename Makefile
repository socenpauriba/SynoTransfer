GO ?= go
PYTHON ?= python3
BINARY ?= bin/synotransfer
.PHONY: all build source check test run dist

all: build source
build:
	$(GO) build -mod=readonly -buildvcs=false -trimpath -o $(BINARY) .
	$(BINARY) languages

source:
	$(GO) run ./cmd/source

check: source
	$(GO) mod verify
	$(GO) vet ./...
	$(PYTHON) -B scripts/check_source.py

test:
	$(GO) test -count=1 ./...
	$(PYTHON) -B -m unittest discover -s tests

run: all
	$(BINARY) serve

dist: check
	$(PYTHON) -B scripts/distribute.py
