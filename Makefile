.PHONY: fmt test vet build check

fmt:
	@files=$$(find . -type f -name '*.go' -not -path './vendor/*'); \\
	if [ -n "$$files" ]; then gofmt -w $$files; fi

test:
	go test ./...

vet:
	go vet ./...

build:
	go build ./...

check: fmt test vet build
