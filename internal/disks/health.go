package disks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Health is a short SMART summary.
type Health struct {
	Passed  *bool  `json:"passed"`
	Temp    int    `json:"temp"`
	Hours   int    `json:"hours"`
	Realloc int    `json:"reallocated"`
	Pending int    `json:"pending"`
	NVMe    bool   `json:"nvme"`
	Worn    int    `json:"worn"`   // percent of an SSD's rated life
	Errors  int    `json:"errors"` // NVMe media errors
	Message string `json:"message,omitempty"`
	// Verdict is ok, warn, fail or unknown, and Reason says why.
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
	// Asleep means the disk was left alone because it has stopped spinning.
	Asleep bool `json:"asleep,omitempty"`
}

// Health asks a disk about itself. With gentle, a sleeping disk isn't woken.
func (m *Manager) Health(ctx context.Context, device string, gentle bool) (Health, error) {
	o, err := m.Overview(ctx)
	if err != nil {
		return Health{}, err
	}
	if d := o.find(device); d == nil || d.Type != "disk" {
		return Health{}, fmt.Errorf("%s isn't a disk", device)
	}
	args := []string{"--json", "--health", "--attributes", "--info"}
	if gentle {
		args = append(args, "--nocheck=standby")
	}
	// smartctl's exit code is a set of flags, so only the output matters.
	raw, _ := m.Run.Output(ctx, "smartctl", append(args, device)...)
	return ParseHealth(raw)
}

func ParseHealth(raw []byte) (Health, error) {
	var s struct {
		Smartctl    struct{ Messages []struct{ String string } }
		PowerMode   json.RawMessage        `json:"power_mode"` // only sent when the check stopped there
		SmartStatus *struct{ Passed bool } `json:"smart_status"`
		Temperature struct{ Current int }
		PowerOnTime struct{ Hours int } `json:"power_on_time"`
		Attrs       struct {
			Table []struct {
				ID  int
				Raw struct{ Value int }
			}
		} `json:"ata_smart_attributes"`
		NVMe *struct {
			Warning int `json:"critical_warning"`
			Used    int `json:"percentage_used"`
			Errors  int `json:"media_errors"`
		} `json:"nvme_smart_health_information_log"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Health{}, errors.New("this disk didn't return any health information")
	}
	h := Health{Temp: s.Temperature.Current, Hours: s.PowerOnTime.Hours, Asleep: s.PowerMode != nil && s.SmartStatus == nil}
	if s.SmartStatus != nil {
		h.Passed = &s.SmartStatus.Passed
	}
	for _, a := range s.Attrs.Table {
		switch a.ID {
		case 5:
			h.Realloc = a.Raw.Value
		case 197:
			h.Pending = a.Raw.Value
		}
	}
	if s.NVMe != nil {
		h.NVMe, h.Worn, h.Errors = true, s.NVMe.Used, s.NVMe.Errors
	}
	if h.Passed == nil && len(s.Smartctl.Messages) > 0 {
		h.Message = s.Smartctl.Messages[0].String
	}
	h.Verdict, h.Reason = "ok", "This disk is healthy."
	switch {
	case h.Passed != nil && !*h.Passed || s.NVMe != nil && s.NVMe.Warning&^2 != 0: // bit 1 is only temperature
		h.Verdict, h.Reason = "fail", "This disk says it is failing. Copy your files off it now."
	case h.Pending > 0:
		h.Verdict, h.Reason = "warn", fmt.Sprintf("%d sectors on this disk can't be read. Make sure you have a backup, and plan to replace it.", h.Pending)
	case h.Realloc > 0:
		h.Verdict, h.Reason = "warn", fmt.Sprintf("This disk has replaced %d damaged sectors. If the number keeps growing, replace the disk.", h.Realloc)
	case h.Errors > 0:
		h.Verdict, h.Reason = "warn", fmt.Sprintf("This disk has had %d read or write errors.", h.Errors)
	case h.Worn >= 90:
		h.Verdict, h.Reason = "warn", fmt.Sprintf("This SSD has used %d%% of the writes it is rated for.", h.Worn)
	case h.Passed == nil:
		h.Verdict, h.Reason = "unknown", "This disk gives no verdict on its health."
	}
	return h, nil
}
