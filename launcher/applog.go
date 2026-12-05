package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// The launcher's own log, logs/launcher.log in the install folder: what it
// found, installed, started and what failed. It goes into bug reports.
// Above 1 MB it becomes launcher.old.log and a new one starts.

var (
	logMu   sync.Mutex
	logRoot string // the install folder whose logs/ get it
)

// SetLogRoot says which install folder the log goes to.
func SetLogRoot(root string) {
	logMu.Lock()
	logRoot = root
	logMu.Unlock()
}

// LauncherLogPath is the log's file ("" before the folder is known).
func LauncherLogPath() string {
	logMu.Lock()
	defer logMu.Unlock()
	if logRoot == "" {
		return ""
	}
	return filepath.Join(Layout{Root: logRoot}.Logs(), "launcher.log")
}

// logf adds a line to the log (the home folder written "~").
func logf(format string, args ...any) {
	p := LauncherLogPath()
	if p == "" {
		return
	}
	line := time.Now().Format("2006-01-02 15:04:05") + "  " + redactHome(fmt.Sprintf(format, args...)) + "\n"
	logMu.Lock()
	defer logMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(p, filepath.Join(filepath.Dir(p), "launcher.old.log"))
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	f.Close()
}

// logStart writes who is running, at start.
func logStart() {
	logf("launcher %s started (%s, %s %s/%s)", Version, Platform(), osVersion(), runtime.GOOS, runtime.GOARCH)
}
