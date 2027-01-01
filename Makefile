BINARY  := bin/rango
PKG     := github.com/ArefShojaei/Rango

.PHONY: build install test fmt vet clean

build:
	mkdir -p bin
	go build -o $(BINARY) ./cmd/rango

install:
	go install $(PKG)/cmd/rango

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -rf bin
