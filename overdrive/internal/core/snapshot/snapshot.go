// Package snapshot wraps snapper for the root config and the @ swap that restores one: GRUB
// boots rootflags=subvol=@ by name, so `snapper rollback` does not apply on this layout.
package snapshot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

const Config = "root"

type Snapshot struct {
	Number      int               `json:"number"`
	Type        string            `json:"type"`
	Pre         int               `json:"pre_number,omitempty"`
	Date        string            `json:"date"` // local time, as `snapper list` prints it; info.xml has UTC
	Description string            `json:"description"`
	Cleanup     string            `json:"cleanup"`
	Userdata    map[string]string `json:"userdata,omitempty"`
}

// ParseList reads `snapper --jsonout list`, skipping snapshot 0 (the live system).
func ParseList(out []byte) ([]Snapshot, error) {
	var raw map[string][]struct {
		Number      int               `json:"number"`
		Type        string            `json:"type"`
		Pre         *int              `json:"pre-number"`
		Date        string            `json:"date"`
		Description string            `json:"description"`
		Cleanup     string            `json:"cleanup"`
		Userdata    map[string]string `json:"userdata"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("snapper list: %w", err)
	}
	var snaps []Snapshot
	for _, r := range raw[Config] {
		if r.Number == 0 {
			continue
		}
		s := Snapshot{Number: r.Number, Type: r.Type, Date: r.Date, Description: r.Description, Cleanup: r.Cleanup, Userdata: r.Userdata}
		if r.Pre != nil {
			s.Pre = *r.Pre
		}
		snaps = append(snaps, s)
	}
	return snaps, nil
}

func List(ctx context.Context, r run.Runner) ([]Snapshot, error) {
	out, err := r.Output(ctx, "snapper", "-c", Config, "--jsonout", "list")
	if err != nil {
		return nil, err
	}
	return ParseList([]byte(out))
}

// CreateArgs is the snapper command for one snapshot; pre > 0 makes it the post of that pre.
// Snapper's number cleanup keeps important ones by their own limit, so frequent Overdrive updates
// cannot push out the last system update's pair, which rollback needs.
func CreateArgs(typ, desc string, pre int, important bool) []string {
	a := []string{"snapper", "-c", Config, "create", "--type", typ, "--print-number",
		"--cleanup-algorithm", "number", "--description", desc}
	if important {
		a = append(a, "--userdata", "important=yes")
	}
	if pre > 0 {
		a = append(a, "--pre-number", strconv.Itoa(pre))
	}
	return a
}

// ParseNumber reads the number --print-number prints.
func ParseNumber(out string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("snapper printed %q, not a snapshot number", strings.TrimSpace(out))
	}
	return n, nil
}
