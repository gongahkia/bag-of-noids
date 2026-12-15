package main

import "testing"

func TestMemoryLimitAppliesOnlyToLongRunningProcesses(t *testing.T) {
	none := func(string) string { return "" }
	for _, tc := range []struct {
		args []string
		want int64
	}{
		{[]string{"ui-backend", "", ""}, chatWorkerMemoryLimit},
		{[]string{"job", "supervisor"}, supervisorMemoryLimit},
		{[]string{"job", "list"}, 0},
		{[]string{"--version"}, 0},
		{nil, 0},
	} {
		if got := memoryLimitFor(tc.args, none); got != tc.want {
			t.Errorf("%v: limit %d, want %d", tc.args, got, tc.want)
		}
	}
	if got := memoryLimitFor([]string{"ui-backend"}, func(string) string { return "1GiB" }); got != 0 {
		t.Fatalf("GOMEMLIMIT should win over the built-in limit, got %d", got)
	}
}
