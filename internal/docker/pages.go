package docker

import (
	"cmp"
	"crypto/tls"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// Page is one of the web pages of a container. Its key is store.MainPage, the port in the container, or one the user's
// own page got.
type Page struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"`
	WebLink
}

// resolve applies the user's changes to the pages that were found, and names the default. A container with pages always
// has one.
func resolve(found []Page, sc store.Shortcut) (pages []Page, standard string) {
	pages = []Page{}
	for _, own := range sc.Pages {
		if own.URL != "" && own.Key == store.MainPage && !slices.ContainsFunc(found, func(p Page) bool { return p.Key == own.Key }) {
			found = slices.Insert(slices.Clone(found), 0, Page{Key: own.Key})
		}
	}
	for _, p := range found {
		if i := slices.IndexFunc(sc.Pages, func(own store.Page) bool { return own.Key == p.Key }); i >= 0 {
			own := sc.Pages[i]
			if own.Hidden {
				continue
			}
			p.Name = cmp.Or(own.Name, p.Name)
			if own.URL != "" {
				p.WebLink = WebLink{URL: own.URL}
			}
		}
		pages = append(pages, p)
	}
	for _, own := range sc.Pages {
		if own.Mine() && own.URL != "" {
			pages = append(pages, Page{Key: own.Key, Name: own.Name, WebLink: WebLink{URL: own.URL}})
		}
	}
	if len(pages) == 0 {
		return pages, ""
	}
	if !slices.ContainsFunc(pages, func(p Page) bool { return p.Key == sc.Page }) {
		return pages, pages[0].Key
	}
	return pages, sc.Page
}

// probe is what was behind a port. Each is asked once for every container, and again only while nothing answers.
type probe struct {
	busy, done, page bool
	tries            int
	next             time.Time
	scheme, title    string
}

const probeTries = 4

// others finds the pages of a running app besides its main one, and gives that one a name. It answers with what is known
// and looks for the rest in the background. Service.mu is held.
func (s *Service) others(c engineContainer, main *WebLink) (name string, list []Page) {
	if main == nil || c.State != "running" {
		for k := range s.probes {
			if strings.HasPrefix(k, c.ID+":") {
				delete(s.probes, k) // it may have other pages when it is back
			}
		}
		return "", nil
	}
	ports := candidates(c.Ports, main.Port)
	if len(ports) == 0 {
		return "", nil
	}
	for _, p := range ports {
		if got := s.probe(c.ID, p); got.page {
			list = append(list, Page{Key: strconv.Itoa(p.PrivatePort), Name: got.title, WebLink: WebLink{Scheme: got.scheme, Host: onlyHost(p), Port: p.PublicPort}})
		}
	}
	if len(list) > 0 {
		name = s.probe(c.ID, Port{IP: main.Host, PublicPort: main.Port}).title
	}
	return name, list
}

// candidates are the ports that could have another page. Main is the port on the server of the known one.
func candidates(ports []Port, main int) []Port {
	seen := []int{}
	for _, p := range ports {
		if p.PublicPort == main {
			seen = append(seen, p.PrivatePort)
		}
	}
	out := []Port{}
	for _, p := range ports {
		if reachable(p) && !slices.Contains(nonWebPorts, p.PrivatePort) && !slices.Contains(seen, p.PrivatePort) {
			seen = append(seen, p.PrivatePort)
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Port) int { return a.PrivatePort - b.PrivatePort })
	return out[:min(len(out), 10)] // some publish hundreds, for something else
}

func (s *Service) probe(id string, p Port) probe {
	key, at := id+":"+strconv.Itoa(p.PublicPort), net.JoinHostPort(cmp.Or(onlyHost(p), "127.0.0.1"), strconv.Itoa(p.PublicPort))
	if s.probes == nil {
		s.probes = map[string]*probe{}
	}
	x := s.probes[key]
	if x == nil {
		x = &probe{}
		s.probes[key] = x
	}
	if !x.busy && !x.done && time.Now().After(x.next) {
		x.busy = true
		go func() {
			scheme, title, page, err := look(at)
			s.mu.Lock()
			defer s.mu.Unlock()
			x.busy, x.tries = false, x.tries+1
			x.scheme, x.title, x.page = scheme, title, page
			x.done = err == nil || x.tries == probeTries
			x.next = time.Now().Add(time.Duration(x.tries) * 15 * time.Second)
		}()
	}
	return *x
}

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// look asks for the page at an address of this server, with and without HTTPS.
func look(at string) (scheme, title string, page bool, err error) {
	for _, scheme = range []string{"http", "https"} {
		if title, page, err = lookWith(scheme, at); page {
			return scheme, title, true, nil
		}
	}
	return "", "", false, err
}

func lookWith(scheme, at string) (string, bool, error) {
	// Nothing secret is sent, and apps make their own certificates.
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 || r.URL.Host != at || r.URL.Scheme != scheme {
				return http.ErrUseLastResponse // the page is somewhere else
			}
			return nil
		}}
	res, err := c.Get(scheme + "://" + at + "/")
	if err != nil {
		return "", false, err
	}
	defer res.Body.Close()
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	asks := res.StatusCode == http.StatusUnauthorized && res.Header.Get("WWW-Authenticate") != ""
	if !asks && (res.StatusCode >= 300 || kind != "text/html" && kind != "application/xhtml+xml") {
		return "", false, nil
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	title := ""
	if m := titleTag.FindSubmatch(raw); m != nil && !asks {
		title = strings.Join(strings.Fields(html.UnescapeString(strings.ToValidUTF8(string(m[1]), ""))), " ")
		if r := []rune(title); len(r) > 40 {
			title = strings.TrimSpace(string(r[:40]))
		}
	}
	return title, true, nil
}

// Link is the page with that key, or without one the default. It is nil if there is none.
func (c Container) Link(key string) *WebLink {
	if key == "" {
		return c.Web
	}
	for i := range c.Pages {
		if c.Pages[i].Key == key {
			return &c.Pages[i].WebLink
		}
	}
	return nil
}
