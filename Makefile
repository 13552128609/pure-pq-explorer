.PHONY: all ui verifier build test e2e clean
export GOPROXY ?= https://goproxy.cn,direct

all: ui verifier build

ui:
	cd web && npm install --no-audit --no-fund && npm run build

verifier:
	cd verifier && npm install --no-audit --no-fund

build:
	go build -o bin/ ./cmd/...

test:
	go vet ./... && go test ./...

e2e: all
	./tests/e2e.sh

clean:
	rm -rf bin web/dist/assets web/dist/index.html
