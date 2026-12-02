.PHONY: check fmt vet lint test

# The gate: formatting, vet, lint and every test. Tests that need the openspec
# CLI or the sibling faro and hostres checkouts skip with a message when absent.
check: fmt vet lint test

fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -count=1 ./...
