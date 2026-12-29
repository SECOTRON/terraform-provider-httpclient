.PHONY: build test testacc testacc-tofu lint fmt check generate docs-check diagrams package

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

generate:
	cd tools && go generate -tags generate ./...

docs-check: generate
	@test -z "$$(git status --porcelain docs/index.md docs/resources docs/data-sources docs/ephemeral-resources docs/actions examples)" || \
		{ git --no-pager diff -- docs examples; echo "run make generate and commit the result"; exit 1; }
	node scripts/ci/check-site.mjs
	python3 scripts/diagrams.py check

# website/diagrams/*.drawio: writes the light page from the dark one and exports both as SVG.
# Needs the draw.io desktop application; docs-check does not.
diagrams:
	python3 scripts/diagrams.py export

# Builds every platform into out/, as the registries expect it. The default is a snapshot,
# version 0.0.1; release.yml clears PACKAGE_FLAGS to build the tagged version.
PACKAGE_FLAGS ?= --snapshot
package:
	goreleaser release $(PACKAGE_FLAGS) --clean --skip=publish,announce
	rm -rf out && mkdir out
	cp dist/*.zip dist/*_SHA256SUMS out/
	set -e; sums=$$(basename out/*_SHA256SUMS); \
		cp terraform-registry-manifest.json "out/$${sums%_SHA256SUMS}_manifest.json"; \
		cd out && shasum -a 256 -c "$$sums"
