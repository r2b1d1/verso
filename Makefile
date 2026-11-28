VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GOBUILD := CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)"
DIR ?= .
NPM := cd web && npm
# npm writes this file on install, so it marks when dependencies are current.
DEPS := web/node_modules/.package-lock.json

PLATFORMS := linux/amd64 linux/arm64 windows/amd64 windows/arm64

.PHONY: build windows release ui test run clean

build: ui
	$(GOBUILD) -o bin/mdtap .

windows: ui
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o bin/mdtap.exe .

release: ui
	set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; if [ $$os = windows ]; then ext=.exe; fi; \
		GOOS=$$os GOARCH=$$arch $(GOBUILD) -o dist/mdtap-$$os-$$arch$$ext .; \
	done

ui: $(DEPS)
	$(NPM) run build

$(DEPS): web/package.json web/package-lock.json
	$(NPM) ci --no-fund --no-audit
	@touch $@

test: $(DEPS)
	go vet ./...
	go test ./...
	$(NPM) test

run: build
	./bin/mdtap "$(DIR)"

clean:
	rm -rf bin dist web/node_modules web/src/plugins/vuetify/icons.css
	find web/dist -mindepth 1 ! -name .gitkeep -delete
