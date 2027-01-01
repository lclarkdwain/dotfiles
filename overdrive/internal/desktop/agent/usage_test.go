package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/confine"
)

// uses runs the command with a made up kernel of 4 CPUs. meanwhile runs while it watches.
func (w *workBox) uses(meanwhile func()) agentsUse {
	w.t.Helper()
	was := usageWatch
	usageWatch = 300 * time.Millisecond
	defer func() { usageWatch = was }()
	timer := time.AfterFunc(100*time.Millisecond, meanwhile)
	defer timer.Stop()
	var got struct{ Data agentsUse }
	out := w.do(cli.ExitOK, "usage", "--json")
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		w.t.Fatal(err, out)
	}
	return got.Data
}

func TestUsage(t *testing.T) {
	w := newWorkBox(t)
	if got := w.uses(func() {}); len(got.Agents) > 0 || got.Memory != 0 || got.Limit != 0 {
		t.Error("nothing runs, but it says ", got)
	}
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	write := func(text string, at ...string) {
		p := filepath.Join(at...)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Error(err)
		}
	}
	sys := filepath.Join(w.sb, "sysroot")
	for i := range 4 {
		write("", sys, "sys/devices/system/cpu/cpu"+strconv.Itoa(i), "online")
	}
	write("", sys, "sys/devices/system/cpu/cpufreq", "x")
	slice := confine.SliceDir(filepath.Join(sys, "sys/fs/cgroup"), os.Getuid())
	pid := 100
	scope := func(name string, mb ...int) {
		procs := ""
		for _, m := range mb { // a third of it is swapped out
			pid++
			procs += strconv.Itoa(pid) + "\n"
			write(fmt.Sprintf("Name:\tx\nVmSwap:\t%d kB\nRssAnon:\t%d kB\nRssFile:\t999999 kB\n", m<<10/4, m<<10/4*3), sys, "proc", strconv.Itoa(pid), "status")
		}
		write(procs, slice, name, "cgroup.procs")
		write("usage_usec 5000000\nuser_usec 1\n", slice, name, "cpu.stat")
	}
	scope("overdrive-agent-chat."+w.id+".50.scope", 400, 600)
	scope("overdrive-agent-review.one.51.scope", 200)
	scope("overdrive-agent-chat.other-work.52.scope", 2000)
	scope("overdrive-check-53.scope", 40)
	write("usage_usec 0\n", slice, "cpu.stat")
	write("5000\n", slice, "memory.current")
	write("anon 1\ninactive_file 1000\nactive_file 500\nslab_reclaimable 100\n", slice, "memory.stat")
	write("max\n", slice, "memory.max")

	got := w.uses(func() {})
	want := []agentUse{{"other-work", 2000 << 20, 0}, {w.id, 1200 << 20, 0}, {"", 40 << 20, 0}}
	if !slices.Equal(got.Agents, want) || got.Memory != 3400 || got.Limit != 0 {
		t.Errorf("%+v", got)
	}

	write("8000\n", slice, "memory.max")
	got = w.uses(func() { // 2 CPUs for the 300 ms, then one more for its reviewer
		write("usage_usec 5600000\n", slice, "overdrive-agent-chat."+w.id+".50.scope", "cpu.stat")
		write("usage_usec 5300000\n", slice, "overdrive-agent-review.one.51.scope", "cpu.stat")
		write("usage_usec 900000\n", slice, "cpu.stat")
	})
	if got.Limit != 8000 || got.CPU < 60 || got.CPU > 75 || got.Agents[1].Chat != w.id || got.Agents[1].CPU != got.CPU || got.Agents[0].CPU != 0 {
		t.Errorf("%+v", got)
	}
}
