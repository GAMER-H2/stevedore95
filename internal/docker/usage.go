package docker

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Usage is what one running container is using right now.
type Usage struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	CPU   float64 `json:"cpu"` // percent of the whole server
	Mem   uint64  `json:"mem"`
	Procs int     `json:"procs"`
	Down  uint64  `json:"down"` // totals since the container started
	Up    uint64  `json:"up"`
	Read  uint64  `json:"read"`
	Write uint64  `json:"write"`
	Error string  `json:"error,omitempty"`
}

type cpuStats struct {
	CPUUsage struct {
		Total uint64 `json:"total_usage"`
	} `json:"cpu_usage"`
	System uint64 `json:"system_cpu_usage"`
}

type containerStats struct {
	CPU    cpuStats `json:"cpu_stats"`
	Before cpuStats `json:"precpu_stats"`
	Memory struct {
		Usage uint64
		Stats map[string]uint64
	} `json:"memory_stats"`
	Pids     struct{ Current int } `json:"pids_stats"`
	Networks map[string]struct {
		Rx uint64 `json:"rx_bytes"`
		Tx uint64 `json:"tx_bytes"`
	}
	Blkio struct {
		Bytes []struct {
			Op    string
			Value uint64
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
}

func (st containerStats) usage() Usage {
	u := Usage{Mem: st.Memory.Usage, Procs: st.Pids.Current}
	if used, all := float64(st.CPU.CPUUsage.Total)-float64(st.Before.CPUUsage.Total), float64(st.CPU.System)-float64(st.Before.System); used > 0 && all > 0 && st.Before.System > 0 {
		u.CPU = min(100, used/all*100)
	}
	// Like docker stats: file cache the kernel can drop isn't really in use.
	cache := st.Memory.Stats["inactive_file"]
	if v, ok := st.Memory.Stats["total_inactive_file"]; ok {
		cache = v
	}
	if cache < u.Mem {
		u.Mem -= cache
	}
	for _, n := range st.Networks {
		u.Down += n.Rx
		u.Up += n.Tx
	}
	for _, b := range st.Blkio.Bytes {
		switch strings.ToLower(b.Op) {
		case "read":
			u.Read += b.Value
		case "write":
			u.Write += b.Value
		}
	}
	return u
}

// Usage measures every running container. Docker needs about a second for it.
func (s *Service) Usage(ctx context.Context) ([]Usage, error) {
	list, err := s.Engine.list(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	out := []Usage{}
	for _, c := range list {
		if c.State != "running" {
			continue
		}
		wg.Go(func() {
			var st containerStats
			err := s.Engine.do(ctx, "GET", "/containers/"+url.PathEscape(c.ID)+"/stats?stream=false", &st)
			u := st.usage()
			u.ID = c.ID
			if len(c.Names) > 0 {
				u.Name = strings.TrimPrefix(c.Names[0], "/")
			}
			if err != nil {
				u.Error = err.Error()
			}
			mu.Lock()
			out = append(out, u)
			mu.Unlock()
		})
	}
	wg.Wait()
	return out, nil
}
