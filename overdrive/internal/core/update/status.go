package update

import (
	"encoding/json"
	"os"
	"time"
)

// Status is $XDG_CACHE_HOME/overdrive/updates.json and the data of `update --check`.
type Status struct {
	Checked   time.Time       `json:"checked"`
	Overdrive OverdriveStatus `json:"overdrive"`
	System    SystemStatus    `json:"system"`
	Stale     bool            `json:"stale"`
	Pending   Pending         `json:"pending"`
	// Extensions are the cloned extensions' incoming commits (ADR 0014).
	Extensions []ExtensionStatus `json:"extensions,omitempty"`
}

type ExtensionStatus struct {
	Name     string `json:"name"`
	Incoming int    `json:"incoming"`
	Checked  bool   `json:"checked"` // false when it has no upstream or its remote was not reachable without a prompt
}

type OverdriveStatus struct {
	Available bool   `json:"available"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
}

type SystemStatus struct {
	Repo       int  `json:"repo"`
	AUR        int  `json:"aur"`
	NewsUnread int  `json:"news_unread"`
	Kernel     bool `json:"kernel"`
}

// KernelPending reports whether a pending repo upgrade moves a kernel.
func KernelPending(pkgs []Pkg) bool {
	for _, p := range pkgs {
		switch p.Name {
		case "linux", "linux-lts", "linux-zen", "linux-hardened":
			return true
		}
	}
	return false
}

func LoadStatus(path string) Status {
	var s Status
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func (s Status) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeJSON(path, append(b, '\n'))
}
