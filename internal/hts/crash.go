package hts

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// crashLogPath picks a private place for the crash log: the user cache dir, else the temp dir.
func crashLogPath() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "hts")
	if os.MkdirAll(dir, 0o700) != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "crash-"+time.Now().Format("20060102-150405")+".log")
}

// reportCrash turns an unexpected panic into a short human message plus a debug log and a
// prefilled bug-report link. The raw stack goes to the log file, not the terminal.
func reportCrash(r any, command string, json bool) int {
	stack := debug.Stack()
	path := crashLogPath()
	body := fmt.Sprintf("hts v%s %s/%s %s\ncommand: %s\npanic: %v\n\n%s", Version, runtime.GOOS, runtime.GOARCH, runtime.Version(), command, r, stack)
	logged := os.WriteFile(path, []byte(body), 0o600) == nil

	title := fmt.Sprintf("crash in `hts %s`: %v", command, r)
	if len(title) > 120 {
		title = title[:120]
	}
	report := fmt.Sprintf("hts v%s on %s/%s\ncommand: hts %s\npanic: %v\n\n(attach the crash log: %s)", Version, runtime.GOOS, runtime.GOARCH, command, r, path)
	link := issuesURL + "/new?title=" + url.QueryEscape(title) + "&body=" + url.QueryEscape(report)

	hint := "report it: " + link
	if logged {
		hint = "details saved to " + path + ". Report it: " + link
	}
	return fail(GlobalFlags{JSON: json}, strings.TrimSpace(command), htsErr("hts hit an unexpected error (this is a bug in hts, not in your setup)", hint, 1))
}
