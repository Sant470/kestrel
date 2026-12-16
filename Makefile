BIN := bin/kestrel

.PHONY: build run serve test vet fmt setup

build:
	go build -o $(BIN) ./cmd/kestrel

run: build
	./$(BIN) $(ARGS)

serve: build
	./$(BIN) serve

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

# copy the example files to the local (git-ignored) ones
setup:
	@test -f config.yaml || cp config.example.yaml config.yaml
