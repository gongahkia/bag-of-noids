package main

import (
	"os"
	"runtime/debug"
	"strings"
)

// Long-running processes get a soft memory limit so the garbage collector
// returns memory sooner on small machines. It never fails an allocation;
// above the limit Go only collects more often. GOMEMLIMIT still wins.
const (
	chatWorkerMemoryLimit = 512 << 20
	supervisorMemoryLimit = 256 << 20
)

func memoryLimitFor(args []string, env func(string) string) int64 {
	if strings.TrimSpace(env("GOMEMLIMIT")) != "" || len(args) == 0 {
		return 0
	}
	switch {
	case args[0] == "ui-backend":
		return chatWorkerMemoryLimit
	case args[0] == "job" && len(args) > 1 && args[1] == "supervisor":
		return supervisorMemoryLimit
	}
	return 0
}

func applyMemoryLimit(args []string) {
	if limit := memoryLimitFor(args, os.Getenv); limit > 0 {
		debug.SetMemoryLimit(limit)
	}
}
