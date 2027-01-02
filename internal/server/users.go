package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/GAMER-H2/stevedore95/internal/desks"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func forbidden(msg string) error { return apiError{http.StatusForbidden, msg} }

// publicUser is a user without the password hash.
type publicUser struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Role    string         `json:"role"`
	Folders []store.Folder `json:"folders"`
	RunApps bool           `json:"runApps"`
	Agents  bool           `json:"agents"`
	Picture string         `json:"picture"` // the PNG itself, as a data: address; or empty
}

func (s *Server) public(u *store.User) *publicUser {
	if u == nil {
		return nil
	}
	return &publicUser{u.ID, u.Name, u.Role, append([]store.Folder{}, u.Folders...), u.RunApps, u.Agents, s.picture(u.ID)}
}

func (s *Server) users(http.ResponseWriter, *http.Request) (any, error) {
	c := s.Store.Get()
	out := []*publicUser{}
	for i := range c.Users {
		out = append(out, s.public(&c.Users[i]))
	}
	return out, nil
}

type userForm struct {
	Name, Password, Role string
	Folders              []store.Folder
	RunApps, Agents      bool
}

// mayManage: admins look after limited users, and only the owner looks after admins.
func mayManage(by *store.User, target *store.User) error {
	if target.Role != store.Limited && by.Role != store.Owner && by.ID != target.ID {
		return forbidden("only the owner can change an admin's account")
	}
	return nil
}

func checkRole(by *store.User, from, to string) error {
	if to != store.Admin && to != store.Limited {
		return bad("the account type must be admin or user")
	}
	if from != to && (from == store.Admin || to == store.Admin) && by.Role != store.Owner {
		return forbidden("only the owner can give or take away admin rights")
	}
	return nil
}

func (s *Server) addUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[userForm](r)
	if err != nil {
		return nil, err
	}
	if err := checkRole(who(r), store.Limited, in.Role); err != nil {
		return nil, err
	}
	if in.Folders, err = s.checkFolders(in.Folders); err != nil {
		return nil, err
	}
	hash, err := s.auth.hash(in.Password)
	if err != nil {
		return nil, err
	}
	var made *publicUser
	err = s.Store.Update(func(c *store.Config) error {
		name, err := c.FreeName(in.Name, "")
		if err != nil {
			return err
		}
		u := store.NewUser(name, in.Role, hash)
		u.Folders, u.RunApps, u.Agents = in.Folders, in.RunApps, in.Agents
		c.Users = append(c.Users, u)
		made = s.public(&u)
		return nil
	})
	if err == nil {
		s.sharingChanged()
		s.learn(made.ID, in.Password)
	}
	return made, err
}

func (s *Server) saveUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[userForm](r)
	if err != nil {
		return nil, err
	}
	if in.Folders, err = s.checkFolders(in.Folders); err != nil {
		return nil, err
	}
	hash := ""
	if in.Password != "" {
		if hash, err = s.auth.hash(in.Password); err != nil {
			return nil, err
		}
	}
	err = s.Store.Update(func(c *store.Config) error {
		by, u := c.User(who(r).ID), c.User(r.PathValue("id"))
		if by == nil || u == nil {
			return apiError{http.StatusNotFound, "this account no longer exists"}
		}
		if err := mayManage(by, u); err != nil {
			return err
		}
		if hash != "" && by.ID == u.ID {
			return bad("change your own password on the Password tab")
		}
		if u.Role == store.Owner {
			if in.Role != store.Owner {
				return bad("the owner can't give up the role; make another admin the owner first")
			}
		} else if err := checkRole(by, u.Role, in.Role); err != nil {
			return err
		}
		name, err := c.FreeName(in.Name, u.ID)
		if err != nil {
			return err
		}
		u.Name, u.Role, u.Folders, u.RunApps, u.Agents = name, in.Role, in.Folders, in.RunApps, in.Agents
		if hash != "" {
			u.PasswordHash = hash
			c.EndSessions(u.ID)
		}
		return nil
	})
	if err == nil {
		s.sharingChanged()
		if in.Password != "" {
			s.Desks.EndShells(func(d desks.Desk) bool { return d.User == r.PathValue("id") })
			s.learn(r.PathValue("id"), in.Password)
		}
	}
	return nil, err
}

func (s *Server) deleteUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	var gone *store.User
	err := s.Store.Update(func(c *store.Config) error {
		by, u := c.User(who(r).ID), c.User(r.PathValue("id"))
		switch {
		case by == nil || u == nil:
			return apiError{http.StatusNotFound, "this account no longer exists"}
		case u.Role == store.Owner:
			return bad("the owner's account can't be deleted; make another admin the owner first")
		case u.ID == by.ID:
			return bad("you can't delete your own account")
		}
		if err := mayManage(by, u); err != nil {
			return err
		}
		id := u.ID
		gone = &store.User{ID: id}
		for _, times := range c.Mines {
			delete(times, id)
		}
		c.EndSessions(id)
		c.Shares = slices.DeleteFunc(c.Shares, func(x store.Share) bool { return x.For == id })
		c.Users = slices.DeleteFunc(c.Users, func(x store.User) bool { return x.ID == id })
		return nil
	})
	if err != nil {
		return nil, err
	}
	if gone != nil && gone.ID != "" {
		s.chats.stop(func(c *chat) bool { return c.user == gone.ID })
		s.Agents.Forget(context.WithoutCancel(r.Context()), gone.ID)
		os.RemoveAll(s.wallpaperDir(gone))
		os.Remove(s.pictureFile(gone.ID))
		s.messages.Forget(gone.ID)
	}
	s.sharingChanged()
	return nil, nil
}

// transfer hands the owner role to an admin. The old owner stays an admin.
func (s *Server) transfer(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[credentials](r)
	if err != nil {
		return nil, err
	}
	if who(r).Role != store.Owner {
		return nil, forbidden("only the owner can hand over the owner role")
	}
	if s.auth.blocked(address(r)) {
		return nil, errThrottled
	}
	if !s.auth.matches(who(r), in.Password) {
		s.auth.failed(address(r))
		return nil, bad("wrong password")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		by, u := c.User(who(r).ID), c.User(r.PathValue("id"))
		if by == nil || by.Role != store.Owner || u == nil {
			return apiError{http.StatusNotFound, "this account no longer exists"}
		}
		if u.Role != store.Admin {
			return bad("only an admin can become the owner; make them an admin first")
		}
		by.Role, u.Role = store.Admin, store.Owner
		return nil
	})
}

// --- what limited users may open

// private folders would let a limited user read secrets or take over the server.
var private = []string{"/etc", "/root", "/proc", "/sys", "/dev", "/run", "/boot", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/var/lib/docker", "/var/lib/stevedore95"}

func (s *Server) checkFolders(in []store.Folder) ([]store.Folder, error) {
	out := []store.Folder{}
	for _, f := range in {
		path, err := files.Clean(f.Path)
		if err != nil {
			return nil, err
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, bad("there is no folder " + path)
		}
		if st, err := os.Stat(real); err != nil || !st.IsDir() {
			return nil, bad(path + " isn't a folder")
		}
		for _, p := range append([]string{s.Store.Get().Settings.StacksDir}, private...) {
			if r, err := filepath.EvalSymlinks(p); err == nil {
				p = r
			}
			if disks.Under(real, p) || disks.Under(p, real) {
				return nil, bad(path + " can't be shared, because it contains or belongs to " + p)
			}
		}
		out = append(out, store.Folder{Path: path, Write: f.Write})
	}
	return out, nil
}

type access int

const (
	read   access = iota // open, list, download, copy from
	write                // create something at this path, or change a file
	remove               // rename, move away or delete; never the shared folder itself
)

var errNoAccess = forbidden("your account can't do that here; ask an admin")

// allow checks a path against the folders a limited user was given. Links are
// followed first, so a link can't lead out of a shared folder.
func allow(u *store.User, path string, how access) error {
	if u.IsAdmin() {
		return nil
	}
	path, err := files.Clean(path)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if how == remove || errors.Is(err, os.ErrNotExist) && how == write {
		// The name itself is acted on, not what it points to.
		if st, lerr := os.Lstat(path); how == write && lerr == nil && st.Mode()&os.ModeSymlink != 0 {
			return errNoAccess // writing through a broken link
		}
		var dir string
		if dir, err = filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
			real = filepath.Join(dir, filepath.Base(path))
		}
	}
	if err != nil || files.InBin(real) {
		return errNoAccess // don't reveal what exists elsewhere
	}
	for _, f := range u.Folders {
		root, err := filepath.EvalSymlinks(f.Path)
		if err != nil || !disks.Under(real, root) || how != read && !f.Write || how == remove && real == root {
			continue
		}
		return nil
	}
	return errNoAccess
}

func allowAll(u *store.User, paths []string, how access) error {
	for _, p := range paths {
		if err := allow(u, p, how); err != nil {
			return err
		}
	}
	return nil
}
