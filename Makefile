GO ?= go

.PHONY: build test vet fmt tidy install

build:
	$(GO) build ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -l -w .

tidy:
	$(GO) mod tidy

# Install the plugin into $(go env GOPATH)/bin for use via Terraform
# dev_overrides. See README "Development".
install:
	$(GO) install ./cmd/terraform-provider-browser
