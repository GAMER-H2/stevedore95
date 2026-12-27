VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: web test check-catalog demo release clean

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
	cp -r licenses release/stevedore95/
	tar -czf release/stevedore95.tar.gz -C release stevedore95

clean:
	rm -rf release web/node_modules
