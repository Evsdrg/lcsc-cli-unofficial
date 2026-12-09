BINARY := lcsc-cli
VERSION ?= 0.1.0
LDFLAGS := -s -w

.PHONY: build run fmt vet test race cover dist clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

fmt:
	gofmt -w *.go

vet:
	go vet ./...

# 单元测试
test:
	go test ./...

# 并发竞态检测（需 CGO，用 gcc 作为 C 编译器）
race:
	CC=gcc CGO_ENABLED=1 go test -race ./...

cover:
	go test -cover ./...

# 交叉编译到常见平台（产物在 dist/）
dist:
	@mkdir -p dist
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe .
	@echo "built into dist/"

clean:
	rm -rf $(BINARY) dist
