package ide

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The fast boot of a guest language is silent; the user's volume comes back
// together with the speed limit of 100 percent, and never when the user has
// sound off (volume -1 means nothing was muted).
func TestEndGuestBootOrder(t *testing.T) {
	for _, vol := range []int{70, -1} {
		var log []string
		deps := Deps{
			SetWarp: func(_ context.Context, _ Session, on bool) error {
				log = append(log, fmt.Sprint("speed100:", !on))
				return nil
			},
			SetVolume: func(_ context.Context, _ Session, v int) error {
				log = append(log, fmt.Sprint("volume", v))
				return nil
			},
			WaitSettled: func(context.Context, Session, time.Duration) error { log = append(log, "settled"); return nil },
			Resume:      func(context.Context, Session) error { log = append(log, "resume"); return nil },
		}
		c := &Controller{deps: deps}
		if err := c.endGuestBoot(context.Background(), nil, true, vol); err != nil {
			t.Fatal(err)
		}
		want := "settled,speed100:true,volume70,resume"
		if vol < 0 {
			want = "settled,speed100:true,resume"
		}
		if got := strings.Join(log, ","); got != want {
			t.Errorf("volume %d: %s, want %s", vol, got, want)
		}
	}
}
