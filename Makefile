PROTO=proto/explore-service.proto

.PHONY: proto build test run

proto:
	protoc --go_out=. --go-grpc_out=. $(PROTO)

build: proto
	GO111MODULE=on go build -o bin/explore ./cmd/server

test: proto
	go test ./...

run: build
	./bin/explore
