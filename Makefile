BINARY := qnap-status
PACKAGE := ./cmd/qnap-status

.PHONY: build test vet fmt clean

build:
	go build -o $(BINARY) $(PACKAGE)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd/qnap-status/*.go

clean:
	rm -f $(BINARY)
