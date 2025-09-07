FROM golang:1.24.1 AS builder

WORKDIR /app

RUN apt-get update \
  && apt-get install -y --no-install-recommends protobuf-compiler git \
  && rm -rf /var/lib/apt/lists/*

RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.1 && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

COPY go.mod ./
RUN go mod download

COPY . .

RUN make build

FROM gcr.io/distroless/base-debian12
WORKDIR /
COPY --from=builder /app/bin/explore /explore
EXPOSE 50051
ENTRYPOINT ["/explore"]
