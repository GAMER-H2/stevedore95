// Package docker talks to the Docker Engine and to docker compose.
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Engine is a small client for the parts of the Docker API we need.
// It uses unversioned paths, so it follows whatever engine is installed.
type Engine struct{ http *http.Client }

func NewEngine(socket string) *Engine {
	return &Engine{http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socket)
		},
	}}}
}

type Port struct {
	IP          string
	PrivatePort int
	PublicPort  int
	Type        string
}

type engineContainer struct {
	ID         string `json:"Id"`
	Names      []string
	Image      string
	ImageID    string
	State      string
	Status     string
	Labels     map[string]string
	Ports      []Port
	HostConfig struct{ NetworkMode string }
}

type notFound struct{ msg string }

func (e notFound) Error() string { return e.msg }

func IsNotFound(err error) bool { var nf notFound; return errors.As(err, &nf) }

func (e *Engine) do(ctx context.Context, method, path string, out any) error {
	return e.send(ctx, method, path, nil, out)
}

func (e *Engine) send(ctx context.Context, method, path string, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if in == nil {
		raw = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := e.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("can't reach Docker: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		var body struct{ Message string }
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		json.Unmarshal(raw, &body)
		if body.Message == "" {
			body.Message = strings.TrimSpace(string(bytes.TrimSpace(raw)))
		}
		if res.StatusCode == http.StatusNotFound {
			return notFound{"Docker: " + body.Message}
		}
		return fmt.Errorf("Docker: %s", body.Message)
	}
	if out == nil {
		io.Copy(io.Discard, res.Body)
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (e *Engine) list(ctx context.Context) ([]engineContainer, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var out []engineContainer
	err := e.do(ctx, "GET", "/containers/json?all=1", &out)
	// The sandboxes of AI agents come and go, and aren't apps.
	return slices.DeleteFunc(out, func(c engineContainer) bool { return c.Labels["stevedore95.agent"] != "" }), err
}

// Action starts, stops, restarts or removes a container.
func (e *Engine) Action(ctx context.Context, id, action string) error {
	p := "/containers/" + url.PathEscape(id)
	switch action {
	case "start", "stop", "restart":
		return e.do(ctx, "POST", p+"/"+action, nil)
	case "remove":
		return e.do(ctx, "DELETE", p+"?force=1", nil)
	}
	return fmt.Errorf("unknown action %q", action)
}

type restartPolicy struct{ Name string }

func (e *Engine) restartPolicy(ctx context.Context, id string) (string, error) {
	var c struct {
		HostConfig struct{ RestartPolicy restartPolicy }
	}
	err := e.do(ctx, "GET", "/containers/"+url.PathEscape(id)+"/json", &c)
	return c.HostConfig.RestartPolicy.Name, err
}

// setRestartPolicy counts at once. The container goes on running.
func (e *Engine) setRestartPolicy(ctx context.Context, id, policy string) error {
	return e.send(ctx, "POST", "/containers/"+url.PathEscape(id)+"/update", map[string]any{"RestartPolicy": restartPolicy{policy}}, nil)
}

// networks lists those that containers can join, apart from the ones every Docker has.
func (e *Engine) networks(ctx context.Context) ([]string, error) {
	var list []struct{ Name, Scope string }
	err := e.do(ctx, "GET", "/networks", &list)
	out := []string{}
	for _, n := range list {
		if !slices.Contains([]string{"host", "none", "bridge", "docker_gwbridge", "ingress"}, n.Name) {
			out = append(out, n.Name)
		}
	}
	slices.Sort(out)
	return out, err
}

type Info struct {
	ServerVersion     string
	OperatingSystem   string
	KernelVersion     string
	Architecture      string
	Driver            string
	DockerRootDir     string
	Containers        int
	ContainersRunning int
	Images            int
}

func (e *Engine) Info(ctx context.Context) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var i Info
	return i, e.do(ctx, "GET", "/info", &i)
}

// configImage is the image reference the container was created with. The list
// endpoint reports a bare ID once the tag has moved to a newer image.
func (e *Engine) configImage(ctx context.Context, id string) (string, error) {
	var c struct{ Config struct{ Image string } }
	err := e.do(ctx, "GET", "/containers/"+url.PathEscape(id)+"/json", &c)
	return c.Config.Image, err
}

type image struct {
	ID          string `json:"Id"`
	RepoDigests []string
}

func (e *Engine) image(ctx context.Context, ref string) (image, error) {
	var i image
	return i, e.do(ctx, "GET", "/images/"+ref+"/json", &i)
}

func (e *Engine) remoteDigest(ctx context.Context, ref string) (string, error) {
	var d struct{ Descriptor struct{ Digest string } }
	err := e.do(ctx, "GET", "/distribution/"+ref+"/json", &d)
	return d.Descriptor.Digest, err
}
