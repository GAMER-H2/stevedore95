package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func (s *Server) disks(_ http.ResponseWriter, r *http.Request) (any, error) {
	o, err := s.Disks.Overview(r.Context())
	return struct {
		disks.Overview
		Erasing     bool          `json:"erasing"`
		HasSnapraid bool          `json:"hasSnapraid"`
		Parity      *store.Parity `json:"parity"`
	}{o, s.Store.Get().Erasing, s.Disks.Has("snapraid"), s.Store.Get().Parity}, err
}

// setErasing unlocks or locks everything that wipes disks.
func (s *Server) setErasing(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ On bool }](r)
	if err != nil {
		return nil, err
	}
	if who(r).Role != store.Owner {
		return nil, forbidden("only the owner can change this")
	}
	log.Printf("erasing disks set to %v by %s from %s", in.On, who(r).Name, r.RemoteAddr)
	return nil, s.Store.Update(func(c *store.Config) error { c.Erasing = in.On; return nil })
}

func (s *Server) mayErase() error {
	if !s.Store.Get().Erasing {
		return forbidden("erasing disks is locked; the owner can allow it in My Computer")
	}
	return nil
}

// needed keeps disks in place that the protection depends on.
func (s *Server) needed(mountpoint string) string {
	if p := s.Store.Get().Parity; p != nil {
		for _, d := range append(slices.Clone(p.Parity), p.Data...) {
			if disks.Under(d.Path, mountpoint) {
				return "this disk is part of the SnapRAID protection. If it is failing, use Rebuild there; otherwise turn the protection off first"
			}
		}
	}
	return ""
}

// diskJob is one operation on disks. Jobs that erase something check the lock.
func (s *Server) diskJob(title string, erases bool, r *http.Request, fn func(context.Context, io.Writer) error) (any, error) {
	if erases {
		if err := s.mayErase(); err != nil {
			return nil, err
		}
		log.Printf("%s: requested by %s from %s", title, who(r).Name, r.RemoteAddr)
	}
	return s.Jobs.Start(title, "disks", fn)
}

func (s *Server) diskOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	op := r.PathValue("op")
	switch op {
	case "mount", "unmount", "attach", "forget", "raid-check", "raid-remove", "raid-drop", "raid-forget":
		in, err := body[struct{ Device, Target, Confirm string }](r)
		if err != nil {
			return nil, err
		}
		switch op {
		case "mount":
			return s.diskJob("Mounting "+in.Device, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.MountDevice(ctx, w, in.Device, in.Target) })
		case "unmount":
			return s.diskJob("Unmounting "+in.Device, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.Unmount(ctx, w, in.Device) })
		case "attach":
			return s.diskJob("Mounting "+in.Device, false, r, func(ctx context.Context, w io.Writer) error {
				if err := s.Disks.Attach(ctx, w, in.Device); err != nil {
					return err
				}
				if gone, err := s.Disks.Missing([]string{in.Device}); err != nil || gone != "" {
					return errors.Join(err, errors.New("the disk isn't connected"))
				}
				return nil
			})
		case "forget":
			return s.diskJob("Forgetting the disk at "+in.Device, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.ForgetMount(ctx, w, in.Device) })
		case "raid-check":
			return nil, s.Disks.CheckArray(r.Context(), in.Device)
		}
		if op == "raid-forget" {
			return s.diskJob("Clearing "+in.Device, true, r, func(ctx context.Context, w io.Writer) error { return s.Disks.Forget(ctx, w, in.Device, in.Confirm) })
		}
		if op == "raid-drop" {
			return s.diskJob("Taking "+in.Target+" out of the array", true, r, func(ctx context.Context, w io.Writer) error { return s.Disks.DropMember(ctx, w, in.Device, in.Target) })
		}
		return s.diskJob("Taking apart "+in.Device, true, r, func(ctx context.Context, w io.Writer) error {
			return s.Disks.RemoveArray(ctx, w, in.Device, in.Confirm)
		})
	case "format":
		in, err := body[disks.FormatRequest](r)
		if err != nil {
			return nil, err
		}
		return s.diskJob("Formatting "+in.Device, true, r, func(ctx context.Context, w io.Writer) error { return s.Disks.Format(ctx, w, in) })
	case "raid-create":
		in, err := body[disks.ArrayRequest](r)
		if err != nil {
			return nil, err
		}
		return s.diskJob("Creating RAID array "+in.Name, true, r, func(ctx context.Context, w io.Writer) error { return s.Disks.CreateArray(ctx, w, in) })
	case "raid-replace":
		in, err := body[disks.MemberRequest](r)
		if err != nil {
			return nil, err
		}
		return s.diskJob("Adding "+in.New.Device+" to the array", true, r, func(ctx context.Context, w io.Writer) error { return s.Disks.ReplaceMember(ctx, w, in) })
	case "pool-check", "pool-create", "pool-update", "pool-remove":
		in, err := body[disks.PoolRequest](r)
		if err != nil {
			return nil, err
		}
		switch op {
		case "pool-check":
			return s.Disks.CheckPool(r.Context(), in)
		case "pool-create":
			return s.diskJob("Creating merged drive "+in.Mountpoint, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.CreatePool(ctx, w, in) })
		case "pool-update":
			return s.diskJob("Changing merged drive "+in.Mountpoint, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.UpdatePool(ctx, w, in) })
		}
		return s.diskJob("Removing merged drive "+in.Mountpoint, false, r, func(ctx context.Context, w io.Writer) error { return s.Disks.RemovePool(ctx, w, in.Mountpoint) })
	case "plan":
		return s.plan(r)
	}
	return nil, bad("unknown operation")
}

// planBody is what the storage wizard decided, to be carried out in one go.
type planBody struct {
	Formats []disks.FormatRequest
	Array   *disks.ArrayRequest
	Pool    *disks.PoolRequest
	Parity  *store.Parity
	Confirm string // the names of all disks that are erased
}

func (s *Server) plan(r *http.Request) (any, error) {
	in, err := body[planBody](r)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for i := range in.Formats {
		f := &in.Formats[i]
		f.Confirm = filepath.Base(f.Device)
		names = append(names, f.Confirm)
	}
	if in.Array != nil {
		in.Array.Confirm = ""
		for _, d := range in.Array.Disks {
			names = append(names, filepath.Base(d.Device))
		}
		in.Array.Confirm = strings.Join(names[len(in.Formats):], " ")
	}
	if want := strings.Join(names, " "); strings.Join(strings.Fields(in.Confirm), " ") != want {
		return nil, bad("type " + want + " to confirm")
	}
	if in.Parity != nil && s.Store.Get().Parity != nil {
		return nil, bad("SnapRAID protection is already set up; add disks to it in Disk Protection")
	}
	// Everything is checked before the first disk is touched.
	if err := s.Disks.CheckPlan(r.Context(), in.Formats, in.Array, in.Pool); err != nil {
		return nil, err
	}
	return s.diskJob("Setting up storage", len(names) > 0, r, func(ctx context.Context, w io.Writer) error {
		for _, f := range in.Formats {
			if err := s.Disks.Format(ctx, w, f); err != nil {
				return err
			}
		}
		if in.Array != nil {
			if err := s.Disks.CreateArray(ctx, w, *in.Array); err != nil {
				return err
			}
		}
		if in.Pool != nil {
			if err := s.Disks.CreatePool(ctx, w, *in.Pool); err != nil {
				return err
			}
		}
		if in.Parity != nil {
			if err := s.setParity(ctx, in.Parity); err != nil {
				return err
			}
			fmt.Fprintln(w, "Protection is set up. The first update runs separately.")
			if _, err := s.startSync(true); err != nil {
				return err
			}
		}
		fmt.Fprintln(w, "Done.")
		return nil
	})
}

var tools = map[string]string{"mergerfs": "mergerfs", "smartmontools": "smartmontools", "mdadm": "mdadm", "snapraid": "snapraid", "rsync": "rsync", "viewer": "xvfb"}

func (s *Server) installTool(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := tools[r.PathValue("name")]
	if name == "" {
		return nil, bad("unknown tool")
	}
	add := func(ctx context.Context, w io.Writer, names ...string) error {
		return s.Run.Stream(ctx, w, "", "apt-get", append([]string{"install", "-y", "--no-install-recommends", "--no-remove"}, names...)...)
	}
	install := func(ctx context.Context, w io.Writer) error {
		return errors.Join(s.Run.Stream(ctx, w, "", "apt-get", "update"), add(ctx, w, name))
	}
	if name == "xvfb" {
		return s.Jobs.Start("Installing the Viewer", "apt", func(ctx context.Context, w io.Writer) error {
			had := s.Viewer != nil && s.Viewer.Installed()
			if err := install(ctx, w); err != nil {
				return err
			}
			// Another sound system can be in the way. Programs work without sound too.
			err := add(ctx, w, "pulseaudio", "libasound2-plugins")
			if err != nil && !had {
				fmt.Fprintln(w, "The sound couldn't be installed, so programs are silent:", err)
				return nil
			}
			return err
		})
	}
	return s.Jobs.Start("Installing "+name, "apt", install)
}
