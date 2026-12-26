// Package stats samples the server's load for the taskbar and System Monitor.
package stats

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/sensors"
)

const (
	Interval = 2 * time.Second
	keep     = 150 // five minutes
)

type Sample struct {
	Time     int64   `json:"time"` // unix ms, server clock
	CPU      float64 `json:"cpu"`
	MemUsed  uint64  `json:"memUsed"`
	MemTotal uint64  `json:"memTotal"`
	Down     float64 `json:"down"` // bytes per second
	Up       float64 `json:"up"`
	Temp     float64 `json:"temp,omitempty"`
}

type Now struct {
	Sample
	DiskUsed  uint64  `json:"diskUsed"`
	DiskTotal uint64  `json:"diskTotal"`
	SwapUsed  uint64  `json:"swapUsed"`
	SwapTotal uint64  `json:"swapTotal"`
	Load      float64 `json:"load"`
	Uptime    uint64  `json:"uptime"`
	ZoneName  string  `json:"zone"`
	Offset    int     `json:"offset"` // seconds east of UTC
}

type System struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Kernel   string `json:"kernel"`
	Arch     string `json:"arch"`
	CPU      string `json:"cpu"`
	Cores    int    `json:"cores"`
}

type Sampler struct {
	mu      sync.Mutex
	history []Sample
}

func (s *Sampler) Run(ctx context.Context) {
	var rx, tx uint64
	var last time.Time
	tick := time.NewTicker(Interval)
	defer tick.Stop()
	cpu.PercentWithContext(ctx, 0, false) // the first call only sets a baseline
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := time.Now()
		p := Sample{Time: now.UnixMilli(), Temp: temperature(ctx)}
		if c, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(c) > 0 {
			p.CPU = c[0]
		}
		if m, err := mem.VirtualMemoryWithContext(ctx); err == nil {
			p.MemUsed, p.MemTotal = m.Total-m.Available, m.Total
		}
		nrx, ntx := traffic(ctx)
		if secs := now.Sub(last).Seconds(); !last.IsZero() && nrx >= rx && ntx >= tx {
			p.Down, p.Up = float64(nrx-rx)/secs, float64(ntx-tx)/secs
		}
		rx, tx, last = nrx, ntx, now
		s.mu.Lock()
		s.history = append(s.history, p)
		if len(s.history) > keep {
			s.history = append([]Sample(nil), s.history[1:]...)
		}
		s.mu.Unlock()
	}
}

// traffic counts physical links only; bridges and veths would count twice.
func traffic(ctx context.Context) (rx, tx uint64) {
	nics, _ := net.IOCountersWithContext(ctx, true)
next:
	for _, n := range nics {
		for _, virtual := range []string{"lo", "docker", "br-", "veth", "virbr", "tun", "tap", "wg", "tailscale", "bond", "vlan"} {
			if strings.HasPrefix(n.Name, virtual) {
				continue next
			}
		}
		rx += n.BytesRecv
		tx += n.BytesSent
	}
	return
}

func temperature(ctx context.Context) (hottest float64) {
	temps, _ := sensors.TemperaturesWithContext(ctx)
	for _, t := range temps {
		k := strings.ToLower(t.SensorKey)
		for _, want := range []string{"coretemp", "k10temp", "zenpower", "cpu", "x86_pkg"} {
			if strings.Contains(k, want) && t.Temperature > hottest && t.Temperature < 150 {
				hottest = t.Temperature
			}
		}
	}
	return
}

func (s *Sampler) History() []Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sample{}, s.history...)
}

func (s *Sampler) Now(ctx context.Context) Now {
	var n Now
	s.mu.Lock()
	if len(s.history) > 0 {
		n.Sample = s.history[len(s.history)-1]
	}
	s.mu.Unlock()
	t := time.Now()
	n.Time = t.UnixMilli()
	n.ZoneName, n.Offset = t.Zone()
	if d, err := disk.UsageWithContext(ctx, "/"); err == nil {
		n.DiskUsed, n.DiskTotal = d.Used, d.Total
	}
	if m, err := mem.SwapMemoryWithContext(ctx); err == nil {
		n.SwapUsed, n.SwapTotal = m.Used, m.Total
	}
	if l, err := load.AvgWithContext(ctx); err == nil {
		n.Load = l.Load1
	}
	n.Uptime, _ = host.UptimeWithContext(ctx)
	return n
}

func Describe(ctx context.Context) System {
	var s System
	if h, err := host.InfoWithContext(ctx); err == nil {
		s.Hostname, s.Kernel, s.Arch = h.Hostname, h.KernelVersion, h.KernelArch
		s.OS = strings.TrimSpace(h.Platform + " " + h.PlatformVersion)
	}
	if c, err := cpu.InfoWithContext(ctx); err == nil && len(c) > 0 {
		s.CPU = c[0].ModelName
	}
	s.Cores, _ = cpu.CountsWithContext(ctx, true)
	return s
}
