.PHONY: build test testacc testacc-tofu lint fmt check

build:
	go build ./...

test:
	go test ./...

# Acceptance tests run a real CLI against an in-process API. No external service is used.
testacc:
	TF_ACC=1 go test ./internal/provider/ -parallel 5 -timeout 20m

testacc-tofu:
	TF_ACC=1 TF_ACC_TERRAFORM_PATH="$$(command -v tofu)" TF_ACC_PROVIDER_HOST=registry.opentofu.org \
		go test ./internal/provider/ -parallel 5 -timeout 20m

fmt:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt -w"; exit 1; }

lint:
	golangci-lint run

check: fmt lint test
