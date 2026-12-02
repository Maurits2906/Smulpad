package data

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestNextRun(t *testing.T) {
	brussels, err := time.LoadLocation("Europe/Brussels")
	if err != nil {
		t.Fatal(err)
	}
	const layout = "2006-01-02 15:04"
	tests := []struct{ name, now, at, want string }{
		{"later today", "2026-12-02 03:00", "04:00", "2026-12-02 04:00"},
		{"already passed", "2026-12-02 05:00", "04:00", "2026-12-03 04:00"},
		{"exactly now", "2026-12-02 04:00", "04:00", "2026-12-03 04:00"},
		{"end of year", "2026-12-31 12:00", "04:00", "2027-01-01 04:00"},
		{"clock goes forward", "2026-03-28 05:00", "04:00", "2026-03-29 04:00"},
		{"clock goes back", "2026-10-24 05:00", "04:00", "2026-10-25 04:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now, _ := time.ParseInLocation(layout, tt.now, brussels)
			at, _ := time.Parse("15:04", tt.at)
			if got := nextRun(now, at).Format(layout); got != tt.want {
				t.Errorf("nextRun(%s, %s) = %s, want %s", tt.now, tt.at, got, tt.want)
			}
		})
	}
}
