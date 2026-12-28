VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: web test check-catalog demo release publish clean

web:
	cd web && npm ci && npm run build

# Runs everything that works without Linux or Docker.
test:
	go vet ./...
	GOOS=linux go vet ./...
	go test -race ./...
	cd web && npm run check && npm test

# Needs internet: confirms every store image and icon still exists.
check-catalog:
	python3 scripts/check-catalog.py

# The full desktop against a simulated server. Log in as "admin" with "password".
demo: web
	go run ./dev/fakehost

release: web
	rm -rf release && mkdir -p release/stevedore95
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o release/stevedore95/stevedore95-linux-amd64 ./cmd/stevedore95
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o release/stevedore95/stevedore95-linux-arm64 ./cmd/stevedore95
	cp packaging/install.sh packaging/uninstall.sh packaging/stevedore95.service release/stevedore95/
	cp -r LICENSE licenses release/stevedore95/
	tar -czf release/stevedore95.tar.gz -C release stevedore95
	packaging/offline.sh

# Puts a release on GitHub, where the Updater finds it.
publish: export NOTES := $(NOTES)
publish:
	@echo "$(VERSION)" | grep -Eqx 'v[0-9]+[.][0-9]+[.][0-9]+' || { echo "Give a version, such as VERSION=v0.2.0"; exit 1; }
	@[ -n "$$NOTES" ] || { echo "Say what is new with NOTES=..."; exit 1; }
	@[ -z "$$(git status --porcelain)" ] || { echo "Commit your changes first."; exit 1; }
	@git fetch -q origin && git merge-base --is-ancestor HEAD origin/main || { echo "Push your changes first."; exit 1; }
	$(MAKE) release VERSION=$(VERSION)
	git tag $(VERSION)
	git push origin $(VERSION)
	gh release create $(VERSION) release/stevedore95.tar.gz release/stevedore95-offline-amd64.tar.gz release/stevedore95-offline-arm64.tar.gz --verify-tag --title "Stevedore95 $(VERSION)" --notes "$$NOTES"

clean:
	rm -rf release release-cache web/node_modules
