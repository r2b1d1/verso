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

TOOL_staticcheck := honnef.co/go/tools/cmd/staticcheck
TOOL_govulncheck := golang.org/x/vuln/cmd/govulncheck
PLATFORMS := linux/amd64 linux/arm64 windows/amd64 windows/arm64

.PHONY: build windows release package tag ui icon notices lint vuln check unit test checkdir run demo clean

build: ui
	$(GOBUILD) -o bin/verso .

windows: ui
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o bin/verso.exe .

release: ui
	mkdir -p dist
	cp LICENSE THIRD_PARTY_NOTICES.md dist/
	set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; if [ $$os = windows ]; then ext=.exe; fi; \
		GOOS=$$os GOARCH=$$arch $(GOBUILD) -o dist/verso-$$os-$$arch$$ext .; \
	done

# The files of a release: one archive per platform, holding the binary with its
# license and notices, and their checksums. Needs zip.
package: release
	set -e; archives=; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; if [ $$os = windows ]; then ext=.exe; fi; \
		name=verso-$(VERSION)-$$os-$$arch; mkdir -p dist/pkg/$$name; \
		cp dist/verso-$$os-$$arch$$ext dist/pkg/$$name/verso$$ext; cp LICENSE THIRD_PARTY_NOTICES.md dist/pkg/$$name/; \
		if [ $$os = windows ]; then \
			archive=$$name.zip; (cd dist/pkg && zip -qr ../$$archive $$name); \
		else \
			archive=$$name.tar.gz; tar -C dist/pkg --owner=0 --group=0 -czf dist/$$archive $$name; \
		fi; \
		archives="$$archives $$archive"; \
	done; cd dist && sha256sum -- $$archives > SHA256SUMS

# Creates the tag of a release: a commit on top of HEAD that adds the built web
# app, which "go install" needs. No branch moves. SIGN=1 signs the tag. The
# commit is put together in an index of its own, leaving yours alone.
tag: ui vuln
	@echo '$(VERSION)' | grep -Eqx 'v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?' || { echo 'verso: set the version, such as: make tag VERSION=v1.2.3' >&2; exit 1; }
	@test -z "$$(git status --porcelain)" || { echo 'verso: commit your changes first' >&2; exit 1; }
	@test -f web/dist/index.html && test -z "$$(find web/dist -path '*/vendor/*')" || { echo 'verso: the web app is missing, or has a "vendor" folder that "go install" would drop' >&2; exit 1; }
	@set -e; export GIT_INDEX_FILE="$$(git rev-parse --absolute-git-dir)/release-index"; \
	git read-tree HEAD; \
	git add --force web/dist; \
	signer=$$(git var GIT_COMMITTER_IDENT | sed 's/>.*/>/'); \
	commit=$$(git commit-tree "$$(git write-tree)" -p HEAD -m 'Release $(VERSION)' -m 'Adds the built web app.' -m "Signed-off-by: $$signer"); \
	git tag $(if $(filter 1,$(SIGN)),-s,-a) -m 'verso $(VERSION)' '$(VERSION)' "$$commit"; \
	echo 'Tagged $(VERSION). Publish it with: git push origin $(VERSION)'

ui: $(DEPS)
	$(NPM) run build

$(DEPS): web/package.json web/package-lock.json
	$(NPM) ci --no-fund --no-audit
	@touch $@

# The icon of the Windows executable, drawn from the logo. The files it writes are
# committed, so builds and "go install" need no extra step.
icon:
	go run -C tools/winicon . -logo ../../web/public/logo.svg -out ../..

# The license texts that every release carries, from what the build really includes.
notices: $(DEPS)
	$(NPM) run notices

# The linters and the vulnerability checker are built at the versions pinned in tools/lint.
bin/tools/%: tools/lint/go.mod tools/lint/go.sum
	cd tools/lint && go build -o ../../$@ $(TOOL_$*)

# go vet, staticcheck and ESLint.
lint: bin/tools/staticcheck $(DEPS)
	go vet ./...
	go vet -C tools/winicon ./...
	bin/tools/staticcheck ./...
	cd tools/winicon && ../../bin/tools/staticcheck ./...
	$(NPM) run lint

# Known vulnerabilities in the Go standard library and modules this code calls. It asks
# vuln.go.dev, so it needs the network, and a Go release older than the fixes fails it.
vuln: bin/tools/govulncheck
	bin/tools/govulncheck ./...

# The tests alone, without the linters.
unit: $(DEPS)
	go test ./...
	$(NPM) test

test: lint unit

# Everything a change should pass: the linters, the tests and the vulnerability check.
check: test vuln

# Before the build, so that a wrong folder is reported at once.
checkdir:
	@test -d "$(DIR)" || { echo 'verso: DIR "$(DIR)" is not a folder. A path such as DIR="$$HOME/notes" works in every shell.' >&2; exit 1; }

run: checkdir build
	./bin/verso $(ARGS) "$(DIR)"

# Serves a copy, so that playing with it leaves the project untouched.
demo: build
	[ -d bin/demo ] || cp -r demo bin/demo
	./bin/verso $(ARGS) bin/demo

clean:
	rm -rf bin dist web/node_modules web/src/plugins/vuetify/icons.css
	find web/dist -mindepth 1 ! -name .gitkeep -delete
