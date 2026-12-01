GO ?= go
.PHONY: build test test-wasm web
build:
	mkdir -p build
	$(GO) build -trimpath -o build/kyrin ./cmd/kyrin
	$(GO) build -trimpath -o build/kyrin-server ./cmd/kyrin-server
test:
	$(GO) test -race ./...
test-wasm:
	GOOS=js GOARCH=wasm $(GO) test -tags=aeadcompat -exec="$$( $(GO) env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/cryptobox ./internal/sshcore ./internal/protocol ./internal/receipt ./internal/trust ./internal/sharecrypto
web:
	npm --prefix web ci --ignore-scripts
	GO="$(GO)" npm --prefix web run build

.PHONY: test-cpp
test-cpp:
	bash scripts/test-cpp.sh
	bash scripts/test-cpp-ssh.sh
