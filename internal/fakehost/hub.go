package fakehost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/GAMER-H2/stevedore95/internal/hub"
)

const readme = "# Whale\n\n<p align=\"center\"><img src=\"https://example.org/a.png\"/></p>\n\n```bash\ndocker run -d -e TZ=Etc/UTC -e WHALE_NAME=moby -e WHALE_KEY=<your key> -e WHALE_PASSWORD=whale -e ALLOW_EMPTY_PASSWORD=yes acme/whale\n```\n\n```yaml\n---\nservices:\n  whale:\n    image: lscr.io/acme/whale:latest\n    environment:\n      - PUID=99\n      - TZ=Etc/UTC\n    volumes:\n      - /path/to/data:/data\n      - /path/to/media:/media #optional\n      - /etc/localtime:/etc/localtime:ro\n    ports:\n      - 8096:80\n```\n\n```yaml\nservices:\n  app:\n    image: acme/whale\n  db:\n    image: postgres\n```\n\n### `WHALE_COLOUR`\n\nThe colour.\n"

// Hub is a small Docker Hub until ctx ends. It has acme/whale, with a description that has examples, and minnow, an
// official image without one. The latter isn't made for every processor.
func Hub(ctx context.Context) *hub.Client {
	type obj = map[string]any
	mux := http.NewServeMux()
	get := func(path string, v any) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(v) })
	}
	whale := obj{"name": "whale", "namespace": "acme", "description": "A big one", "full_description": readme, "star_count": 5, "pull_count": 1234567}
	minnow := obj{"name": "minnow", "namespace": "library", "description": "A small one", "full_description": "Small.", "star_count": 9, "pull_count": 99}
	latest := obj{"name": "latest", "images": []obj{{"architecture": "amd64", "os": "linux", "digest": "sha256:m"}}}
	arm := obj{"name": "arm", "images": []obj{{"architecture": "arm64", "os": "linux", "digest": "sha256:m"}}}
	get("/v1/search", obj{"num_pages": 2, "results": []obj{{"name": "acme/whale", "description": "A big one", "star_count": 5, "pull_count": 1234567}, {"name": "library/minnow", "is_official": true}}})
	get("/v2/repositories/library/{$}", obj{"results": []obj{minnow, {"name": "old", "namespace": "library", "description": "DEPRECATED; use minnow"}}})
	get("/v2/repositories/acme/whale/{$}", whale)
	get("/v2/repositories/library/minnow/{$}", minnow)
	get("/v2/repositories/{who}/{name}/tags/{$}", obj{"results": []obj{{"name": "2.0", "images": latest["images"]}, latest, arm}})
	get("/v2/repositories/{who}/{name}/tags/latest/{$}", latest)
	get("/v2/repositories/{who}/{name}/tags/arm/{$}", arm)
	get("/token", obj{"token": "t"})
	get("/registry/{who}/{name}/manifests/{digest}", obj{"config": obj{"digest": "sha256:c"}})
	get("/registry/{who}/{name}/blobs/{digest}", obj{"config": obj{"ExposedPorts": obj{"80/tcp": obj{}, "53/udp": obj{}}, "Volumes": obj{"/data": obj{}, "/var/data": obj{}}}})
	srv := httptest.NewServer(mux)
	context.AfterFunc(ctx, srv.Close)
	return &hub.Client{Hub: srv.URL + "/v2", Index: srv.URL + "/v1", Registry: srv.URL + "/registry", Auth: srv.URL, Arch: "amd64"}
}
