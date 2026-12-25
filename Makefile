.PHONY: fmt test vet build check

fmt:
	@find . -type f -name '*.go' -not -path './vendor/*' -print0 | xargs -0 -r gofmt -w

test:
	go test ./...

vet:
	go vet ./...

build:
	go build ./...

check: fmt test vet build
