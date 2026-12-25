.PHONY: fmt test vet build check

fmt:
	@find . -type f -name '*.go' -not -path './vendor/*' -exec gofmt -w {} +

test:
	go test ./...

vet:
	go vet ./...

build:
	go build ./...

check: fmt test vet build
