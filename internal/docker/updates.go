package docker

import (
	"context"
	"strings"
	"sync"
	"time"
)

type UpdateStatus struct {
	Container string `json:"container"`
	Stack     string `json:"stack,omitempty"`
	Image     string `json:"image"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

// CheckUpdates compares each container's image with the registry. Nothing is pulled.
func (s *Service) CheckUpdates(ctx context.Context) ([]UpdateStatus, error) {
	list, err := s.Engine.list(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]UpdateStatus, len(list))
	gate := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, c := range list {
		wg.Go(func() {
			gate <- struct{}{}
			defer func() { <-gate }()
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			out[i] = s.checkOne(cctx, c)
		})
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates = map[string]UpdateStatus{}
	for i, c := range list {
		s.updates[c.ID] = out[i]
	}
	return out, nil
}

func (s *Service) checkOne(ctx context.Context, c engineContainer) UpdateStatus {
	st := UpdateStatus{Image: c.Image, Stack: c.Labels[labelProject]}
	if len(c.Names) > 0 {
		st.Container = strings.TrimPrefix(c.Names[0], "/")
	}
	ref := c.Image
	if strings.HasPrefix(ref, "sha256:") {
		r, err := s.Engine.configImage(ctx, c.ID)
		if err != nil {
			st.Error = err.Error()
			return st
		}
		ref, st.Image = r, r
	}
	if strings.Contains(ref, "@sha256:") || strings.HasPrefix(ref, "sha256:") {
		return st // pinned to one exact image on purpose
	}
	local, err := s.Engine.image(ctx, ref)
	if err != nil && !IsNotFound(err) {
		st.Error = err.Error()
		return st
	}
	if err == nil && local.ID != c.ImageID {
		st.Available = true // newer image already downloaded, container not recreated yet
		return st
	}
	if len(local.RepoDigests) == 0 {
		return st // built on this server
	}
	remote, err := s.Engine.remoteDigest(ctx, ref)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Available = remote != ""
	for _, d := range local.RepoDigests {
		if strings.HasSuffix(d, "@"+remote) {
			st.Available = false
		}
	}
	return st
}
