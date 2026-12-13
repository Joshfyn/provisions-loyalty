.PHONY: help generate vet test

help:
	@echo "make generate - install mockery if needed and regenerate every mock"
	@echo "make vet      - gofmt and go vet"
	@echo "make test     - regenerate mocks, then run every test (set TEST_DATABASE_URL for the API tests)"

# mockery v2, pinned so every machine generates identical mocks
MOCKERY_VERSION = v2.53.3
MOCKERY         = $(shell go env GOPATH)/bin/mockery

generate:
	@if ! $(MOCKERY) --version 2>/dev/null | grep -q '$(MOCKERY_VERSION)'; then \
		go install github.com/vektra/mockery/v2@$(MOCKERY_VERSION); \
	fi
	@for f in $$(find . -name interface.go); do \
		(cd $$(dirname $$f) && PATH="$$(go env GOPATH)/bin:$$PATH" go generate ./interface.go) || exit 1; \
	done

vet:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...

test: generate
	go test ./... -count=1
