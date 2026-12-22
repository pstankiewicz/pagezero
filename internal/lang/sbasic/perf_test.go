package sbasic

import (
	"strings"
	"testing"
	"time"
)

// Many unclosed PROCs must not make Assist quadratic (audit 53, A53-P1).
func TestAssistManyOpenProcsLinear(t *testing.T) {
	src := []byte(strings.Repeat("proc a(\n", 40000))
	start := time.Now()
	Assist(src, nil)
	if d := time.Since(start); d > speedFactor*3*time.Second {
		t.Fatalf("Assist took %v", d)
	}
}
