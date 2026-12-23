.PHONY: build run test clean dist install all

BINARY := chpp
CHMM := chmm
VERSION := 2.5.1

# 默认：编译出完全独立的静态二进制（无外部依赖，可直接拷贝到任何同架构 Linux 运行）
build:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BINARY) .

chmm:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(CHMM) ./cmd/chmm

# 完全静态链接（连 libc 都不依赖，可在任何 Linux 上裸跑）
static:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BINARY) .

run: build
	./$(BINARY)

repl: build
	./$(BINARY)

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY) $(CHMM)
	rm -rf dist/

# 交叉编译：生成多平台独立二进制到 dist/
dist:
	@mkdir -p dist
	@echo "=== 编译多平台独立二进制 ==="
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-linux-arm64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-darwin-amd64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-darwin-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chpp-windows-arm64.exe .
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-linux-amd64 ./cmd/chmm
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-linux-arm64 ./cmd/chmm
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-darwin-amd64 ./cmd/chmm
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-darwin-arm64 ./cmd/chmm
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-windows-amd64.exe ./cmd/chmm
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/chmm-windows-arm64.exe ./cmd/chmm
	@echo "=== 完成，产物在 dist/ ==="
	@ls -lh dist/

# 安装到系统 PATH（默认 /usr/local/bin）
install: build
	install -m 0755 $(BINARY) /usr/local/bin/$(BINARY)

# 运行示例
hello: build
	./$(BINARY) run examples/hello.chpp

fib: build
	./$(BINARY) run examples/fibonacci.chpp

oop: build
	./$(BINARY) run examples/oop.chpp

.PHONY: hello fib oop
