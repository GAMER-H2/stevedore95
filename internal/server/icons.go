package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// IconCache downloads app icons once and keeps them on disk, so the browser
// never contacts other sites itself.
type IconCache struct {
	Dir string

	mu     sync.Mutex
	misses map[string]time.Time
}

const iconBase = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/png/"

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,80}$`)
	iconClient = &http.Client{Timeout: 15 * time.Second}
)

func validIcon(src string) bool {
	return slugRe.MatchString(src) || strings.HasPrefix(src, "https://") && len(src) < 500
}

func (c *IconCache) get(ctx context.Context, src string) ([]byte, error) {
	if !validIcon(src) {
		return nil, errors.New("not an icon")
	}
	path := filepath.Join(c.Dir, digest(src))
	if raw, err := os.ReadFile(path); err == nil {
		return raw, nil
	}
	c.mu.Lock()
	missed := time.Since(c.misses[src]) < time.Hour
	c.mu.Unlock()
	if missed {
		return nil, apiError{http.StatusNotFound, "no such icon"}
	}
	raw, err := fetchIcon(ctx, src)
	if err != nil {
		if ctx.Err() == nil {
			c.mu.Lock()
			if c.misses == nil {
				c.misses = map[string]time.Time{}
			}
			c.misses[src] = time.Now()
			c.mu.Unlock()
		}
		return nil, apiError{http.StatusNotFound, err.Error()}
	}
	if err := os.MkdirAll(c.Dir, 0o700); err == nil {
		store.WriteFile(path, raw, 0o600)
	}
	return raw, nil
}

func fetchIcon(ctx context.Context, src string) ([]byte, error) {
	url := src
	if !strings.HasPrefix(src, "https://") {
		url = iconBase + src + ".png"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	res, err := iconClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "image/") {
		return nil, fmt.Errorf("no icon there (%s)", res.Status)
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && len(raw) > limit {
		err = errors.New("icon is too large")
	}
	return raw, err
}

func (s *Server) icon(_ http.ResponseWriter, r *http.Request) (any, error) {
	if id, ok := strings.CutPrefix(r.FormValue("src"), "program:"); ok { // followed by @ and its version
		id, _, _ = strings.Cut(id, "@")
		raw, err := s.Programs.Icon(id)
		return map[string]any{"data": raw}, err
	}
	raw, err := s.Icons.get(r.Context(), r.FormValue("src"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": raw}, nil
}
