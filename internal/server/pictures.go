package server

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// The picture of a user, for the Start menu of some themes. The desktop makes
// it small and square before it sends it.
const (
	pictureSide = 256
	pictureSize = 512 << 10
)

func (s *Server) pictureFile(id string) string { return filepath.Join(s.Data, "pictures", id+".png") }

func (s *Server) picture(id string) string {
	raw, err := os.ReadFile(s.pictureFile(id))
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

// pictured is the user in the address, if the caller may change their picture.
func (s *Server) pictured(r *http.Request) (*store.User, error) {
	by, c := who(r), s.Store.Get()
	u := c.User(r.PathValue("id"))
	if !by.IsAdmin() && (u == nil || u.ID != by.ID) {
		return nil, forbidden("only admins can do that")
	}
	if u == nil {
		return nil, apiError{http.StatusNotFound, "this account no longer exists"}
	}
	return u, mayManage(by, u)
}

func (s *Server) savePicture(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.pictured(r)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, pictureSize+1))
	if err != nil {
		return nil, err
	}
	wrong := bad("this picture can't be used")
	if len(raw) > pictureSize {
		return nil, wrong
	}
	// The size is checked first: a small file can hold an enormous picture.
	if c, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil || c.Width > pictureSide || c.Height > pictureSide {
		return nil, wrong
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		return nil, wrong
	}
	if err := os.MkdirAll(filepath.Join(s.Data, "pictures"), 0o700); err != nil {
		return nil, err
	}
	if err := store.WriteFile(s.pictureFile(u.ID), raw, 0o600); err != nil {
		return nil, err
	}
	return s.public(u), nil
}

func (s *Server) deletePicture(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.pictured(r)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(s.pictureFile(u.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return s.public(u), nil
}
