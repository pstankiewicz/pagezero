package ui

import (
	"sync"
	"testing"

	"pagezero/internal/settings"
)

// The Git worker reads the history switch while the UI applies the
// settings: run both under -race.
func TestHistoryOffIsRaceFree(t *testing.T) {
	var s state
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 500 {
			s.histConfigure(settings.History{Enabled: i%2 == 0})
		}
	}()
	go func() {
		defer wg.Done()
		for range 500 {
			_ = s.lh.isOff()
			_ = s.histPeek()
		}
	}()
	wg.Wait()
}
