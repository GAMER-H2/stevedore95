package server

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

type score struct {
	Name string `json:"name"`
	Time int    `json:"time"` // ms
	Mine bool   `json:"mine"`
}

var mineLevels = []string{"beginner", "intermediate", "expert"}

// bestTimes lists every user's best Minesweeper time by level, fastest first.
func bestTimes(c store.Config, me string) map[string][]score {
	out := map[string][]score{}
	for _, l := range mineLevels {
		out[l] = []score{}
		for id, ms := range c.Mines[l] {
			if u := c.User(id); u != nil {
				out[l] = append(out[l], score{u.Name, ms, id == me})
			}
		}
		slices.SortFunc(out[l], func(a, b score) int { return cmp.Or(cmp.Compare(a.Time, b.Time), cmp.Compare(a.Name, b.Name)) })
	}
	return out
}

func (s *Server) mines(_ http.ResponseWriter, r *http.Request) (any, error) {
	return bestTimes(s.Store.Get(), who(r).ID), nil
}

func (s *Server) saveMines(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Level string
		Time  int
	}](r)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(mineLevels, in.Level) || in.Time < 1 || in.Time > 24*3600*1000 {
		return nil, bad("that isn't a valid time")
	}
	me := who(r).ID
	if old, ok := s.Store.Get().Mines[in.Level][me]; !ok || in.Time < old {
		err = s.Store.Update(func(c *store.Config) error {
			if c.Mines == nil {
				c.Mines = map[string]map[string]int{}
			}
			if c.Mines[in.Level] == nil {
				c.Mines[in.Level] = map[string]int{}
			}
			c.Mines[in.Level][me] = in.Time
			return nil
		})
	}
	return bestTimes(s.Store.Get(), me), err
}
