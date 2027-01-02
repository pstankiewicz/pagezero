package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"pagezero/internal/gametest"
)

func TestGameRowReportsTruncatedFailures(t *testing.T) {
	res := gametest.Result{Failed: 300}
	for i := 0; i < gametest.MaxFailures; i++ {
		res.Failures = append(res.Failures, gametest.Failure{Frame: i, What: "mem $d020"})
	}
	var row gameRow
	row.addFailures(res)
	b, _ := json.Marshal(row)
	s := string(b)
	if row.Passed || !strings.Contains(s, `"failed_asserts":300`) || !strings.Contains(s, `"failures_truncated":true`) {
		t.Fatal(s)
	}
}
