package crashwatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/root"
)

const (
	ptraceSeize     = 0x4206
	ptraceInterrupt = 0x4207
	ptraceEventStop = 128
	waitAll         = 0x40000000 // __WALL
	pageSize        = 4096
)

// countLimit is how long the shell may stand still.
const countLimit = 3 * time.Second

type typeCount struct {
	name string
	n    int
}

type kindSize struct {
	name  string
	bytes uint64
}

// census is what a count found: sizes and type names, never contents.
type census struct {
	kinds   []kindSize
	types   []typeCount
	scanned uint64
	cut     bool // the time limit ended it early
	paused  time.Duration
}

// takeCensus pauses every thread of pid, counts, and lets them go. The kernel also lets them go
// when the thread that paused them ends, so nothing here can leave the shell frozen: the
// goroutine keeps its thread to itself and takes it down on return.
func takeCensus(r root.Roots, pid int, limit time.Duration) (census, error) {
	type result struct {
		c   census
		err error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()               // never unlocked: the thread ends with the goroutine
		if syscall.Gettid() == os.Getpid() { // Go parks the main thread instead of ending it
			done <- result{err: errors.New("the count would run on the main thread")}
			return
		}
		start := time.Now()
		held, err := pause(r, pid, start.Add(limit/2))
		if err != nil {
			release(held)
			done <- result{err: err}
			return
		}
		c, err := count(r, pid, start.Add(limit))
		release(held)
		c.paused = time.Since(start)
		done <- result{c, err}
	}()
	select {
	case res := <-done:
		return res.c, res.err
	case <-time.After(limit + time.Second):
		return census{}, errStuck
	}
}

// errStuck means the counting thread did not come back; only ending the process is sure to free
// the shell.
var errStuck = errors.New("the count did not finish in time")

func ptrace(req, tid int, data uintptr) error {
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PTRACE, uintptr(req), uintptr(tid), 0, data, 0, 0); e != 0 {
		return e
	}
	return nil
}

// pause stops the threads and returns each with the signal it must get back on release.
func pause(r root.Roots, pid int, deadline time.Time) (map[int]syscall.Signal, error) {
	held := map[int]syscall.Signal{}
	for {
		tids, err := os.ReadDir(r.SysPath(fmt.Sprintf("proc/%d/task", pid)))
		if err != nil {
			return held, err
		}
		fresh := false
		for _, t := range tids {
			tid, _ := strconv.Atoi(t.Name())
			if _, ok := held[tid]; ok {
				continue
			}
			if err := ptrace(ptraceSeize, tid, 0); err != nil {
				if tid == pid {
					return held, fmt.Errorf("not allowed to pause the shell: %w", err)
				}
				continue // a thread that just ended
			}
			ptrace(ptraceInterrupt, tid, 0)
			sig, ok := waitStop(tid, deadline)
			if !ok {
				return held, fmt.Errorf("thread %d did not stop", tid)
			}
			held[tid] = sig
			fresh = true
		}
		if !fresh { // no thread started meanwhile
			return held, nil
		}
	}
}

func waitStop(tid int, deadline time.Time) (syscall.Signal, bool) {
	for {
		var ws syscall.WaitStatus
		got, err := syscall.Wait4(tid, &ws, waitAll|syscall.WNOHANG, nil)
		switch {
		case err != nil && err != syscall.EINTR, got == tid && !ws.Stopped():
			return 0, true // it ended
		case got == tid:
			if uint32(ws)>>16 == ptraceEventStop {
				return 0, true
			}
			return ws.StopSignal(), true
		case time.Now().After(deadline):
			return 0, false
		}
		time.Sleep(200 * time.Microsecond)
	}
}

func release(held map[int]syscall.Signal) {
	for tid, sig := range held {
		ptrace(syscall.PTRACE_DETACH, tid, uintptr(sig))
	}
}

// region is one mapping from /proc/PID/smaps.
type region struct {
	start, end uint64
	perms      string
	path       string
	anon, swap uint64
	rss        uint64
}

var regionLine = regexp.MustCompile(`^([0-9a-f]+)-([0-9a-f]+) (\S{4}) \S+ \S+ \S+ *(.*)$`)

func parseSmaps(b []byte) []region {
	var out []region
	for l := range bytes.Lines(b) {
		s := strings.TrimRight(string(l), "\n")
		if m := regionLine.FindStringSubmatch(s); m != nil {
			a, _ := strconv.ParseUint(m[1], 16, 64)
			z, _ := strconv.ParseUint(m[2], 16, 64)
			out = append(out, region{start: a, end: z, perms: m[3], path: m[4]})
			continue
		}
		if len(out) == 0 {
			continue
		}
		f := strings.Fields(s)
		if len(f) < 3 {
			continue
		}
		n, _ := strconv.ParseUint(f[1], 10, 64)
		cur := &out[len(out)-1]
		switch f[0] {
		case "Rss:":
			cur.rss = n << 10
		case "Anonymous:":
			cur.anon = n << 10
		case "Swap:":
			cur.swap = n << 10
		}
	}
	return out
}

func (g region) library() bool {
	return strings.HasPrefix(g.path, "/") && !strings.HasPrefix(g.path, "/dev/") && !strings.HasPrefix(g.path, "/memfd:")
}

func (g region) kind() string {
	switch {
	case strings.HasPrefix(g.path, "/memfd:JSGCHeap"):
		return "JavaScript objects"
	case strings.Contains(g.path, ":QtQml"):
		return "JavaScript engine"
	case strings.HasPrefix(g.path, "/dev/"), strings.HasPrefix(g.path, "anon_inode:"):
		return "graphics driver"
	case g.library():
		return "programs and libraries"
	case strings.HasPrefix(g.path, "[stack"):
		return "stacks"
	case strings.HasPrefix(g.path, "/memfd:"):
		return "shared memory"
	}
	return "other data (objects, text, images)"
}

func kinds(rs []region) []kindSize {
	sum := map[string]uint64{}
	for _, g := range rs {
		n := g.anon + g.swap
		if !g.library() && g.rss > g.anon {
			n += g.rss - g.anon
		}
		sum[g.kind()] += n
	}
	var out []kindSize
	for k, n := range sum {
		if n >= mib {
			out = append(out, kindSize{k, n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].bytes > out[j].bytes })
	return out
}

// span is an address range that can hold C++ type tables.
type span struct{ start, end uint64 }

type spans struct {
	all  []span
	near [1 << 16]bool // a quick no for most values: 2 MiB blocks, hashed
}

func newSpans(rs []region) *spans {
	s := &spans{}
	for _, g := range rs {
		if g.library() && g.perms[0] == 'r' && g.perms[2] != 'x' {
			s.all = append(s.all, span{g.start, g.end})
			for b := g.start >> 21; b <= (g.end-1)>>21; b++ {
				s.near[b&0xffff] = true
			}
		}
	}
	sort.Slice(s.all, func(i, j int) bool { return s.all[i].start < s.all[j].start })
	return s
}

func (s *spans) has(v uint64) bool {
	if v&7 != 0 || !s.near[(v>>21)&0xffff] {
		return false
	}
	i := sort.Search(len(s.all), func(i int) bool { return s.all[i].end > v })
	return i < len(s.all) && s.all[i].start <= v
}

// count tallies the values in the shell's own memory that point at a C++ type table: every
// object of a class with virtual functions starts with one.
func count(r root.Roots, pid int, deadline time.Time) (census, error) {
	var c census
	b, err := os.ReadFile(r.SysPath(fmt.Sprintf("proc/%d/smaps", pid)))
	if err != nil {
		return c, err
	}
	rs := parseSmaps(b)
	c.kinds = kinds(rs)
	mem, err := os.Open(r.SysPath(fmt.Sprintf("proc/%d/mem", pid)))
	if err != nil {
		return c, err
	}
	defer mem.Close()
	pages, err := os.Open(r.SysPath(fmt.Sprintf("proc/%d/pagemap", pid)))
	if err != nil {
		return c, err
	}
	defer pages.Close()

	sp := newSpans(rs)
	seen := map[uint64]int{}
	buf := make([]byte, 256*pageSize)
	pm := make([]byte, 256*8)
	for _, g := range rs {
		if g.library() || g.perms[:2] != "rw" || strings.HasPrefix(g.path, "/dev/") || strings.HasPrefix(g.path, "[v") {
			continue
		}
		for at := g.start; at < g.end; {
			if time.Now().After(deadline) {
				c.cut = true
				c.types = name(mem, sp, seen)
				return c, nil
			}
			n := min((g.end-at)/pageSize, 256)
			if _, err := pages.ReadAt(pm[:n*8], int64(at/pageSize*8)); err != nil {
				break
			}
			for i := uint64(0); i < n; {
				// only pages that exist: reading the others would create them
				j := i
				for j < n && binary.LittleEndian.Uint64(pm[j*8:])>>62 != 0 {
					j++
				}
				if j == i {
					i++
					continue
				}
				part := buf[:(j-i)*pageSize]
				if got, _ := mem.ReadAt(part, int64(at+i*pageSize)); got > 0 {
					c.scanned += uint64(got)
					for o := 0; o+8 <= got; o += 8 {
						if v := binary.LittleEndian.Uint64(part[o:]); sp.has(v) {
							seen[v]++
						}
					}
				}
				i = j
			}
			at += n * pageSize
		}
	}
	c.types = name(mem, sp, seen)
	return c, nil
}

const (
	topTypes = 15
	minCount = 100
)

var mangled = regexp.MustCompile(`^\*?[0-9A-Z][A-Za-z0-9_]+$`)

// name turns the most frequent values into class names. A type table is preceded by its offset
// (0 for the object's main table) and a pointer to the type's description, which points at the name.
// Values that do not lead to a name are not type tables.
func name(mem *os.File, sp *spans, seen map[uint64]int) []typeCount {
	vs := make([]uint64, 0, len(seen))
	for v, n := range seen {
		if n >= minCount {
			vs = append(vs, v)
		}
	}
	sort.Slice(vs, func(i, j int) bool { return seen[vs[i]] > seen[vs[j]] })
	var out []typeCount
	for _, v := range vs {
		if len(out) == topTypes {
			break
		}
		var w [16]byte
		if _, err := mem.ReadAt(w[:], int64(v-16)); err != nil || binary.LittleEndian.Uint64(w[:]) != 0 {
			continue
		}
		info := binary.LittleEndian.Uint64(w[8:])
		if !sp.has(info) {
			continue
		}
		if _, err := mem.ReadAt(w[:], int64(info)); err != nil {
			continue
		}
		at := binary.LittleEndian.Uint64(w[8:])
		if !sp.has(at &^ 7) {
			continue
		}
		text := make([]byte, 256)
		got, _ := mem.ReadAt(text, int64(at))
		if i := bytes.IndexByte(text[:got], 0); i > 0 && mangled.Match(text[:i]) {
			out = append(out, typeCount{demangle(string(text[:i])), seen[v]})
		}
	}
	return out
}

// demangle reads plain and nested class names; anything richer stays as the compiler wrote it.
func demangle(s string) string {
	in := strings.TrimPrefix(s, "*")
	nested := strings.HasPrefix(in, "N") && strings.HasSuffix(in, "E")
	if nested {
		in = in[1 : len(in)-1]
	}
	var parts []string
	for in != "" {
		i := 0
		for i < len(in) && in[i] >= '0' && in[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(in[:i])
		if err != nil || n == 0 || i+n > len(in) {
			return s
		}
		parts = append(parts, in[i:i+n])
		in = in[i+n:]
	}
	if len(parts) == 0 || (len(parts) > 1 && !nested) {
		return s
	}
	return strings.Join(parts, "::")
}
