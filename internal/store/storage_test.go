package store

import (
	"testing"
	"time"
)

func TestScheduleLatest(t *testing.T) {
	now := time.Date(2027, 1, 6, 10, 30, 0, 0, time.UTC) // a Wednesday
	for want, s := range map[string]Schedule{
		"2027-01-06 10:15": {Every: "hour", Minute: 15},
		"2027-01-06 09:45": {Every: "hour", Minute: 45},
		"2027-01-06 03:00": {Every: "day", Hour: 3},
		"2027-01-05 23:00": {Every: "day", Hour: 23},
		"2027-01-04 03:00": {Every: "week", Weekday: 1, Hour: 3},
		"2026-12-30 11:00": {Every: "week", Weekday: 3, Hour: 11},
		"2026-12-28 04:00": {Every: "month", Day: 28, Hour: 4},
		"0001-01-01 00:00": {Every: "never"},
	} {
		if got := s.Latest(now).Format("2006-01-02 15:04"); got != want {
			t.Errorf("%+v: %s, want %s", s, got, want)
		}
	}
	if (Schedule{Every: "month"}).OK() || (Schedule{Every: "day", Hour: 24}).OK() || (Schedule{}).OK() {
		t.Error("bad schedules pass")
	}
}
