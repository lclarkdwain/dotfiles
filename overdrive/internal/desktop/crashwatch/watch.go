// Package crashwatch watches the shell's memory from beside it and, when it runs away, records
// what filled it: sizes, type names and function names, never contents. The shell's memory can
// hold the login password. A diagnostic; ADR 0024 says when to remove it.
package crashwatch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"overdrive/internal/core/root"
)

const (
	busyAt    = 800 * mib  // look more often from here
	countAt   = 1500 * mib // count what is in it from here: unlocking reaches 1200, the unit's limit is 2 GiB
	calmAt    = 1000 * mib // back to normal: the next rise counts again
	calm      = time.Second
	busy      = 200 * time.Millisecond
	keepLog   = 7 * 24 * time.Hour
	perDay    = 3
	recentLen = 60
	stamp     = "2006-01-02T15:04:05"
	fileStamp = "2006-01-02T150405"
)

type action int

const (
	nothing action = iota
	countShell
	reportChild
)

// watcher decides; it touches nothing itself.
type watcher struct {
	recent            []reading
	counted, reported bool // once per rise
}

func (w *watcher) see(r reading) action {
	if w.recent = append(w.recent, r); len(w.recent) > recentLen {
		w.recent = w.recent[1:]
	}
	if r.own() < calmAt {
		w.counted = false
	}
	if r.child.mem < calmAt {
		w.reported = false
	}
	switch {
	case !w.counted && r.own() >= countAt:
		w.counted = true
		return countShell
	case !w.reported && r.child.mem >= countAt:
		w.reported = true
		return reportChild
	}
	return nothing
}

// own adds the group's shared memory: the JavaScript heap counts there a second time, and the limit
// counts both.
func (r reading) own() uint64 { return r.shell + r.group.shmem }

func (r reading) busy() bool { return r.shell >= busyAt || r.group.anon+r.group.shmem >= busyAt }

func (r reading) line() string {
	s := fmt.Sprintf("%s shell=%d group=%d shared=%d files=%d swap=%d", r.at.Format(stamp), r.shell/mib, r.group.anon/mib, r.group.shmem/mib, r.group.file/mib, r.group.swap/mib)
	if r.child.name != "" {
		s += fmt.Sprintf(" largest=%s:%d", strings.ReplaceAll(r.child.name, " ", "_"), r.child.mem/mib)
	}
	return s
}

// Dir holds the log and the reports.
func Dir(r root.Roots) string { return filepath.Join(r.State, "overdrive", "crash-watch") }

func logPath(dir string) string    { return filepath.Join(dir, "memory.log") }
func unseenPath(dir string) string { return filepath.Join(dir, "unseen") }

func appendLog(dir, line string) error {
	f, err := os.OpenFile(logPath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\n")
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// trimLog drops lines older than a week.
func trimLog(dir string, now time.Time) error {
	b, err := os.ReadFile(logPath(dir))
	if err != nil {
		return nil // no log yet
	}
	oldest := now.Add(-keepLog).Format(stamp)
	var keep strings.Builder
	for l := range strings.Lines(string(b)) {
		if l >= oldest {
			keep.WriteString(l)
		}
	}
	if keep.Len() == len(b) {
		return nil
	}
	tmp := logPath(dir) + ".new"
	if err := os.WriteFile(tmp, []byte(keep.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, logPath(dir))
}

// reports lists the report files, newest first.
func reports(dir string) []string {
	fs, _ := filepath.Glob(filepath.Join(dir, "report-*.txt"))
	sort.Sort(sort.Reverse(sort.StringSlice(fs)))
	return fs
}

func reportsOn(dir string, day time.Time) int {
	fs, _ := filepath.Glob(filepath.Join(dir, "report-"+day.Format("2006-01-02")+"T*.txt"))
	return len(fs)
}

// report renders one event. c is nil when a child was the large one.
func report(w *watcher, c *census, cerr error, functions []string) string {
	last := w.recent[len(w.recent)-1]
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("Shell memory report, %s", last.at.Format("2006-01-02 15:04:05"))
	p("")
	if c == nil && cerr == nil {
		p("%s, running inside the shell's group, holds %d MB. The shell itself holds %d MB.", last.child.name, last.child.mem/mib, last.shell/mib)
	} else {
		p("The shell holds %d MB of its own.", last.shell/mib)
	}
	p("The group: %d MB of data, %d MB shared, %d MB of cached files, %d MB swapped out.", last.group.anon/mib, last.group.shmem/mib, last.group.file/mib, last.group.swap/mib)
	if cerr != nil {
		p("\nThe count failed: %v", cerr)
	}
	if c != nil && cerr == nil {
		p("\nWhat kind of memory")
		for _, k := range c.kinds {
			p("%9d MB  %s", k.bytes/mib, k.name)
		}
		p("\nMost frequent objects (%d MB looked at, shell paused %d ms)", c.scanned/mib, c.paused.Milliseconds())
		for _, t := range c.types {
			p("%9d  %s", t.n, t.name)
		}
		if c.cut {
			p("The time limit ended the count early; the numbers are lower than the real ones.")
		}
	}
	if len(functions) > 0 {
		p("\nWhat the shell was running")
		for _, f := range functions {
			p("  %s", f)
		}
	}
	p("\nThe last readings: seconds before, shell MB, group MB")
	for _, r := range w.recent {
		p("%9.1f %6d %6d", last.at.Sub(r.at).Seconds(), r.shell/mib, r.group.anon/mib)
	}
	return b.String()
}
