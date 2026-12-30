// Package hub finds images on Docker Hub, and works out how to set one up. It needs no account.
package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Client asks Docker Hub. Make it with New.
type Client struct {
	Hub, Index, Registry, Auth string
	// Arch is the kind of processor that images are for.
	Arch string

	mu    sync.Mutex
	cache map[string]answer
}

type answer struct {
	raw []byte
	at  time.Time
}

// New asks the real Docker Hub, for images that run on this server.
func New() *Client {
	return &Client{Hub: "https://hub.docker.com/v2", Index: "https://index.docker.io/v1", Registry: "https://registry-1.docker.io/v2", Auth: "https://auth.docker.io", Arch: runtime.GOARCH}
}

var (
	client = &http.Client{Timeout: 20 * time.Second}
	// ErrNone is the answer for an image that does not exist.
	ErrNone = errors.New("there is no such image on Docker Hub")
	errBusy = errors.New("Docker Hub has had too many questions from this network; try again later")
)

// get reads JSON, and remembers it for a few minutes: less than the five that a token is good for.
func (c *Client) get(ctx context.Context, address, token, accept string, out any) error {
	c.mu.Lock()
	have, ok := c.cache[address]
	c.mu.Unlock()
	if !ok || time.Since(have.at) > 4*time.Minute {
		raw, err := fetch(ctx, address, token, accept)
		if err != nil {
			return err
		}
		have = answer{raw, time.Now()}
		c.mu.Lock()
		if len(c.cache) > 200 || c.cache == nil {
			c.cache = map[string]answer{}
		}
		c.cache[address] = have
		c.mu.Unlock()
	}
	if err := json.Unmarshal(have.raw, out); err != nil {
		return errors.New("Docker Hub sent an answer that makes no sense")
	}
	return nil
}

func fetch(ctx context.Context, address, token, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Stevedore95")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("Docker Hub can't be reached")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNone
	case res.StatusCode == http.StatusTooManyRequests:
		return nil, errBusy
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Docker Hub answered with an error (%d)", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

// Image is one in a list.
type Image struct {
	Name        string `json:"name"` // without "library/", as in docker pull
	Description string `json:"description"`
	Stars       int    `json:"stars"`
	Pulls       int64  `json:"pulls"`
	Official    bool   `json:"official"`
}

type Page struct {
	Images []Image `json:"images"`
	More   bool    `json:"more"`
}

func short(name string) string { return strings.TrimPrefix(name, "library/") }

func full(name string) string {
	if !strings.Contains(name, "/") {
		return "library/" + name
	}
	return name
}

// Search finds images by words, as docker search does.
func (c *Client) Search(ctx context.Context, words string, page int) (Page, error) {
	var in struct {
		Pages   int `json:"num_pages"`
		Results []struct {
			Name, Description string
			Stars             int   `json:"star_count"`
			Pulls             int64 `json:"pull_count"`
			Official          bool  `json:"is_official"`
		}
	}
	out := Page{Images: []Image{}}
	err := c.get(ctx, fmt.Sprintf("%s/search?q=%s&n=25&page=%d", c.Index, url.QueryEscape(words), max(page, 1)), "", "", &in)
	for _, r := range in.Results {
		out.Images = append(out.Images, Image{short(r.Name), r.Description, r.Stars, r.Pulls, r.Official})
	}
	out.More = max(page, 1) < in.Pages
	return out, err
}

var publisher = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// By lists what somebody publishes, the most used first. The official images are by library.
func (c *Client) By(ctx context.Context, who string, page int) (Page, error) {
	if !publisher.MatchString(who) {
		return Page{}, ErrNone
	}
	var in struct {
		Next    string
		Results []repo
	}
	out := Page{Images: []Image{}}
	err := c.get(ctx, fmt.Sprintf("%s/repositories/%s/?page_size=50&ordering=pull_count&page=%d", c.Hub, who, max(page, 1)), "", "", &in)
	for _, r := range in.Results {
		if !strings.HasPrefix(r.Description, "DEPRECATED") {
			out.Images = append(out.Images, r.image())
		}
	}
	out.More = in.Next != ""
	return out, err
}

type repo struct {
	Name, Namespace, Description string
	Readme                       string    `json:"full_description"`
	Stars                        int       `json:"star_count"`
	Pulls                        int64     `json:"pull_count"`
	Updated                      time.Time `json:"last_updated"`
}

func (r repo) image() Image {
	return Image{short(r.Namespace + "/" + r.Name), r.Description, r.Stars, r.Pulls, r.Namespace == "library"}
}

// About is the page of one image.
type About struct {
	Image
	Publisher string    `json:"publisher"`
	Readme    string    `json:"readme"`
	Updated   time.Time `json:"updated"`
	Tags      []string  `json:"tags"`
}

var imageName = regexp.MustCompile(`^(?:[a-z0-9_-]{1,64}/)?[a-z0-9][a-z0-9._-]{0,200}$`)

func (c *Client) about(ctx context.Context, name string) (repo, error) {
	var r repo
	if !imageName.MatchString(name) {
		return r, ErrNone
	}
	return r, c.get(ctx, c.Hub+"/repositories/"+full(name)+"/", "", "", &r)
}

type tag struct {
	Name   string
	Images []struct{ Architecture, OS, Digest string }
}

func (t tag) digest(arch string) string {
	for _, i := range t.Images {
		if i.Architecture == arch && (i.OS == "linux" || i.OS == "") {
			return i.Digest
		}
	}
	return ""
}

func (c *Client) tags(ctx context.Context, name string) ([]tag, error) {
	var in struct{ Results []tag }
	err := c.get(ctx, c.Hub+"/repositories/"+full(name)+"/tags/?page_size=100", "", "", &in)
	return in.Results, err
}

// Get describes an image. Its tags are the newest ones for this processor, with latest first.
func (c *Client) Get(ctx context.Context, name string) (About, error) {
	r, err := c.about(ctx, name)
	if err != nil {
		return About{}, err
	}
	out := About{Image: r.image(), Publisher: r.Namespace, Readme: r.Readme, Updated: r.Updated, Tags: []string{}}
	list, err := c.tags(ctx, name)
	for _, t := range list {
		if t.digest(c.Arch) != "" {
			out.Tags = append(out.Tags, t.Name)
		}
	}
	if i := slices.Index(out.Tags, "latest"); i > 0 {
		out.Tags = append([]string{"latest"}, slices.Delete(out.Tags, i, i+1)...)
	} else if i < 0 {
		if t, err := c.tag(ctx, name, "latest"); err == nil && t.digest(c.Arch) != "" { // it can be an old one
			out.Tags = append([]string{"latest"}, out.Tags...)
		}
	}
	return out, err
}

var tagName = regexp.MustCompile(`^\w[\w.-]{0,127}$`)

func (c *Client) tag(ctx context.Context, name, which string) (tag, error) {
	var t tag
	if !tagName.MatchString(which) {
		return t, ErrNone
	}
	return t, c.get(ctx, c.Hub+"/repositories/"+full(name)+"/tags/"+which+"/", "", "", &t)
}

// config is what the maker wrote into the image.
type config struct {
	ExposedPorts map[string]any
	Volumes      map[string]any
}

const manifests = "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

func (c *Client) config(ctx context.Context, name, digest string) (config, error) {
	name = full(name)
	var pass struct{ Token string }
	if err := c.get(ctx, c.Auth+"/token?service=registry.docker.io&scope=repository:"+name+":pull", "", "", &pass); err != nil {
		return config{}, err
	}
	var m struct{ Config struct{ Digest string } }
	if err := c.get(ctx, c.Registry+"/"+name+"/manifests/"+digest, pass.Token, manifests, &m); err != nil {
		return config{}, err
	}
	var in struct{ Config config }
	return in.Config, c.get(ctx, c.Registry+"/"+name+"/blobs/"+m.Config.Digest, pass.Token, "", &in)
}
