VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# Go prints every command it runs while building; V=0 keeps it quiet.
V ?= 1
GOBUILD := CGO_ENABLED=0 go build $(if $(filter-out 0,$(V)),-x) -trimpath -ldflags "-s -w -X main.version=$(VERSION)"
DIR ?= .
# Extra flags for run and demo, such as ARGS=--open.
ARGS ?=
NPM := cd web && npm
# npm writes this file on install, so it marks when dependencies are current.
DEPS := web/node_modules/.package-lock.json

PLATFORMS := linux/amd64 linux/arm64 windows/amd64 windows/arm64

.PHONY: build windows release package ui test checkdir run demo clean

build: ui
	$(GOBUILD) -o bin/mdtap .

windows: ui
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o bin/mdtap.exe .

release: ui
	mkdir -p dist
	cp LICENSE THIRD_PARTY_NOTICES.md dist/
	set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; if [ $$os = windows ]; then ext=.exe; fi; \
		GOOS=$$os GOARCH=$$arch $(GOBUILD) -o dist/mdtap-$$os-$$arch$$ext .; \
	done

# The files of a release: one archive per platform, holding the binary with its
# license and notices, and their checksums. Needs zip.
package: release
	set -e; archives=; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; if [ $$os = windows ]; then ext=.exe; fi; \
		name=mdtap-$(VERSION)-$$os-$$arch; mkdir -p dist/pkg/$$name; \
		cp dist/mdtap-$$os-$$arch$$ext dist/pkg/$$name/mdtap$$ext; cp LICENSE THIRD_PARTY_NOTICES.md dist/pkg/$$name/; \
		if [ $$os = windows ]; then \
			archive=$$name.zip; (cd dist/pkg && zip -qr ../$$archive $$name); \
		else \
			archive=$$name.tar.gz; tar -C dist/pkg --owner=0 --group=0 -czf dist/$$archive $$name; \
		fi; \
		archives="$$archives $$archive"; \
	done; cd dist && sha256sum -- $$archives > SHA256SUMS

ui: $(DEPS)
	$(NPM) run build

$(DEPS): web/package.json web/package-lock.json
	$(NPM) ci --no-fund --no-audit
	@touch $@

test: $(DEPS)
	go vet ./...
	go test ./...
	$(NPM) test

# Before the build, so that a wrong folder is reported at once.
checkdir:
	@test -d "$(DIR)" || { echo 'mdtap: DIR "$(DIR)" is not a folder. A path such as DIR="$$HOME/notes" works in every shell.' >&2; exit 1; }

run: checkdir build
	./bin/mdtap $(ARGS) "$(DIR)"

# Serves a copy, so that playing with it leaves the project untouched.
demo: build
	[ -d bin/demo ] || cp -r demo bin/demo
	./bin/mdtap $(ARGS) bin/demo

clean:
	rm -rf bin dist web/node_modules web/src/plugins/vuetify/icons.css
	find web/dist -mindepth 1 ! -name .gitkeep -delete
