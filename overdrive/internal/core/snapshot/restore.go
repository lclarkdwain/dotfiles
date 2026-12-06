package snapshot

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/run"
)

// Layout is where the system and its snapshots live, read from fstab so a booted snapshot
// (which carries the same fstab) finds them too.
type Layout struct {
	Device     string `json:"device"`
	RootSV     string `json:"root_subvolume"`     // normally @
	SnapSV     string `json:"snapshot_subvolume"` // @snapshots, or @.snapshots on archinstall
	BootedFrom string `json:"booted_from"`
}

func Detect(ctx context.Context, r run.Runner) (Layout, error) {
	q := func(args ...string) string {
		out, _ := r.Output(ctx, "findmnt", args...)
		return strings.TrimSpace(out)
	}
	if fs := q("-no", "FSTYPE", "/"); fs != "btrfs" {
		return Layout{}, fmt.Errorf("/ is %q, not btrfs", fs)
	}
	l := Layout{Device: q("-no", "SOURCE", "--nofsroot", "/"), BootedFrom: q("-no", "FSROOT", "/")}
	l.RootSV = fstabSubvol(q("-s", "-no", "OPTIONS", "/"), "@")
	l.SnapSV = fstabSubvol(q("-s", "-no", "OPTIONS", "/.snapshots"), "@snapshots")
	if l.Device == "" {
		return l, errors.New("cannot find the device of /")
	}
	return l, nil
}

func fstabSubvol(opts, def string) string {
	for _, o := range strings.Split(opts, ",") {
		if v, ok := strings.CutPrefix(o, "subvol="); ok && strings.TrimPrefix(v, "/") != "" {
			return strings.TrimPrefix(v, "/")
		}
	}
	return def
}

// Restorer works on the filesystem top level mounted at Top.
type Restorer struct {
	Ctx    context.Context
	Run    run.Runner
	Top    string
	Layout Layout
	Now    func() time.Time
	// Sandbox skips the inode check: a plain directory stands in for a subvolume.
	Sandbox bool
}

type Plan struct {
	Number      int      `json:"number"`
	Date        string   `json:"date"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	BootedFrom  string   `json:"booted_from"`
	Broken      string   `json:"broken"` // where the current @ goes
	Nested      []string `json:"nested,omitempty"`
}

func (r *Restorer) isSubvol(p string) bool {
	fi, err := os.Stat(p)
	if err != nil || !fi.IsDir() {
		return false
	}
	if r.Sandbox {
		return true
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Ino == 256 // every btrfs subvolume root has inode 256
}

func (r *Restorer) Plan(n int) (*Plan, error) {
	l := r.Layout
	if fi, err := os.Stat(filepath.Join(r.Top, l.SnapSV)); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("no %s subvolume at the top level; this layout was not set up by the snapshots module", l.SnapSV)
	}
	if !r.isSubvol(filepath.Join(r.Top, l.SnapSV, fmt.Sprint(n), "snapshot")) {
		return nil, fmt.Errorf("snapshot %d does not exist; see: overdrive snapshot list", n)
	}
	if !r.isSubvol(filepath.Join(r.Top, l.RootSV)) {
		return nil, fmt.Errorf("no %s subvolume at the top level; refusing to guess the layout", l.RootSV)
	}
	p := &Plan{Number: n, BootedFrom: l.BootedFrom, Broken: l.RootSV + ".broken-" + r.Now().Format("20060102-150405")}
	var info struct {
		Type        string `xml:"type"`
		Date        string `xml:"date"`
		Description string `xml:"description"`
	}
	if b, err := os.ReadFile(filepath.Join(r.Top, l.SnapSV, fmt.Sprint(n), "info.xml")); err == nil {
		xml.Unmarshal(b, &info)
	}
	p.Type, p.Date, p.Description = info.Type, info.Date, info.Description
	// Subvolumes nested inside @ (/var/lib/machines, portables, container storage) are not part
	// of the snapshot; they move over to the restored system.
	out, err := r.Run.Output(r.Ctx, "btrfs", "subvolume", "list", "-o", filepath.Join(r.Top, l.RootSV))
	if err != nil {
		return nil, fmt.Errorf("listing nested subvolumes: %w", err)
	}
	p.Nested = ParseNested(out, l.RootSV)
	return p, nil
}

// ParseNested reads `btrfs subvolume list -o` into paths relative to the root subvolume.
func ParseNested(out, rootSV string) []string {
	var rels []string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		p := strings.TrimPrefix(f[len(f)-1], "<FS_TREE>/")
		if rel, ok := strings.CutPrefix(p, rootSV+"/"); ok && rel != "" {
			rels = append(rels, rel)
		}
	}
	return rels
}

// Apply sets the current @ aside and makes a writable copy of the snapshot the new @. Nothing is
// deleted. log reports each nested subvolume moved or left behind.
func (r *Restorer) Apply(p *Plan, log func(string, ...any)) error {
	l := r.Layout
	cur, broken := filepath.Join(r.Top, l.RootSV), filepath.Join(r.Top, p.Broken)
	src := filepath.Join(r.Top, l.SnapSV, fmt.Sprint(p.Number), "snapshot")
	if err := os.Rename(cur, broken); err != nil {
		return err
	}
	if _, err := r.Run.Output(r.Ctx, "btrfs", "subvolume", "snapshot", src, cur); err != nil {
		if rerr := os.Rename(broken, cur); rerr != nil {
			return fmt.Errorf("snapshot copy failed (%v) and putting %s back failed: %w; mount the top level and rename %s to %s", err, l.RootSV, rerr, p.Broken, l.RootSV)
		}
		return fmt.Errorf("snapshot copy failed; the original %s is back: %w", l.RootSV, err)
	}
	for _, rel := range p.Nested {
		dest := filepath.Join(cur, rel)
		if entries, err := os.ReadDir(dest); err == nil && len(entries) == 0 {
			os.Remove(dest)
		} else if err == nil {
			log("/%s left in %s: the restored system has its own files there", rel, p.Broken)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(broken, rel), dest); err != nil {
			return fmt.Errorf("moving nested subvolume /%s: %w", rel, err)
		}
		log("moved nested subvolume /%s into the restored system", rel)
	}
	return nil
}

// Broken lists the @.broken-* copies earlier restores left at the top level.
func (r *Restorer) Broken() []string {
	matches, _ := filepath.Glob(filepath.Join(r.Top, r.Layout.RootSV+".broken-*"))
	for i, m := range matches {
		matches[i] = filepath.Base(m)
	}
	sort.Strings(matches)
	return matches
}

// Cleanup deletes the named broken copies; only from the restored system, so a bad restore
// still has its way back.
func (r *Restorer) Cleanup(names []string) error {
	if r.Layout.BootedFrom != "/"+r.Layout.RootSV {
		return fmt.Errorf("booted from %s, not /%s: reboot into the restored system first", r.Layout.BootedFrom, r.Layout.RootSV)
	}
	for _, n := range names {
		if _, err := r.Run.Output(r.Ctx, "btrfs", "subvolume", "delete", "--recursive", filepath.Join(r.Top, n)); err != nil {
			return err
		}
	}
	return nil
}
