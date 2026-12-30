package server

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// recycledFor is what a user sees in the Recycle Bin: admins everything, others what they deleted.
func (s *Server) recycledFor(u *store.User) ([]files.Deleted, error) {
	list, err := s.Files.Recycled()
	if !u.IsAdmin() {
		list = slices.DeleteFunc(list, func(d files.Deleted) bool { return d.By != u.ID })
	}
	return list, err
}

func (s *Server) recycled(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, err := s.recycledFor(who(r))
	return map[string]any{"items": list}, err
}

// recycle answers with what can't go to the Recycle Bin and is still there.
func (s *Server) recycle(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Paths []string }](r)
	if err != nil {
		return nil, err
	}
	if allowAll(who(r), in.Paths, remove) != nil {
		return nil, errNoAccess
	}
	left, err := s.Files.Recycle(in.Paths, who(r).ID)
	return map[string]any{"left": left}, err
}

func (s *Server) recycledOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ IDs []string }](r)
	if err != nil {
		return nil, err
	}
	u := who(r)
	list, err := s.recycledFor(u)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(d files.Deleted) bool { return !slices.Contains(in.IDs, d.ID) })
	switch r.PathValue("op") {
	case "restore":
		var errs []error
		for _, d := range list { // the newest first: folders were deleted after what was in them
			err := mayReturn(u, d.Path)
			if err == nil {
				err = s.Files.Restore(d)
			}
			errs = append(errs, err)
		}
		return nil, errors.Join(errs...)
	case "delete":
		count := strconv.Itoa(len(list)) + " item(s)"
		return s.Jobs.Start("Deleting "+count, "recycle", func(_ context.Context, w io.Writer) error { return s.Files.Forget(w, list) })
	}
	return nil, bad("unknown operation")
}

// mayReturn checks the folder something goes back to, or the closest one that is still there.
func mayReturn(u *store.User, path string) error {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil || dir == "/" {
			return allow(u, dir, write)
		}
	}
}

// expire deletes old items of the Recycle Bin, once a day so that disks can sleep.
func (s *Server) expire() {
	days := s.Store.Get().Settings.Fill().RecycleDays
	if now := time.Now(); s.Files != nil && days > 0 && now.Sub(s.watch.emptied) > 24*time.Hour {
		s.watch.emptied = now
		go func() {
			if err := s.Files.Expire(time.Duration(days)*24*time.Hour, now); err != nil {
				log.Printf("recycle bin: %v", err)
			}
		}()
	}
}
