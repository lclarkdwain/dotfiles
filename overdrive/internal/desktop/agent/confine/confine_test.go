package confine

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func TestFree(t *testing.T) {
	for _, c := range []struct {
		cores []string // of each CPU
		want  []int
	}{
		{[]string{"0-1", "0-1", "2-3", "2-3", "4-5", "4-5", "6", "7"}, []int{0, 1}},
		{[]string{"0,4", "1,5", "2,6", "3,7", "0,4", "1,5", "2,6", "3,7"}, []int{0, 4}},
		{[]string{"0", "1", "2", "3"}, []int{0}},
		{[]string{"0-1", "0-1"}, nil}, // too few to give any away
		{[]string{"", "", "", ""}, []int{0}},
	} {
		dir := t.TempDir()
		for i, core := range c.cores {
			at := filepath.Join(dir, "cpu"+strconv.Itoa(i), "topology")
			os.MkdirAll(at, 0o755)
			os.WriteFile(filepath.Join(at, "thread_siblings_list"), []byte(core+"\n"), 0o644)
		}
		os.MkdirAll(filepath.Join(dir, "cpufreq"), 0o755)
		if got := Free(dir); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.cores, got, c.want)
		}
	}
}
