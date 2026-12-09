package netease

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

// Prints what NetEase serves a song at, with each file's size, for looking
// at by hand: NM_QUALITY_ID=186016 go test ./internal/netease -run Qualities.
func TestQualitiesLive(t *testing.T) {
	raw := os.Getenv("NM_QUALITY_ID")
	if raw == "" {
		t.Skip("NM_QUALITY_ID not set")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	deviceOnce.Do(func() { deviceID = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123" })
	signed := RestoreSession()
	t.Logf("restored session: %v", signed)
	for _, level := range Levels {
		st, err := SongURLContext(context.Background(), id, level)
		if err != nil {
			t.Logf("  %-9s error %v", level, err)
			continue
		}
		t.Logf("  %-9s got %-9s %8.2f MB", level, st.Level, float64(st.Size)/(1<<20))
	}
	start := time.Now()
	qs := SongQualities(context.Background(), id)
	t.Logf("%d levels in %v", len(qs), time.Since(start).Round(time.Millisecond))
	for _, q := range qs {
		t.Logf("  %-9s %8.2f MB", q.Level, float64(q.Size)/(1<<20))
	}
}
