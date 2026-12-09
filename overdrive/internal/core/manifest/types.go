// Package manifest loads modules, profiles and the host file, and resolves which modules a
// machine gets.
package manifest

import (
	"io/fs"

	"overdrive/internal/core/hw"
)

type Scope string

const (
	User   Scope = "user"
	System Scope = "system"
)

// Base names a module subdirectory that deploys to a fixed root.
type Base string

const (
	BaseConfig Base = "config" // $XDG_CONFIG_HOME
	BaseHome   Base = "home"   // $HOME
	BaseData   Base = "data"   // $XDG_DATA_HOME
	BaseBin    Base = "bin"    // ~/.local/bin in dev mode; the package in release mode
	BaseUnits  Base = "units"  // $XDG_CONFIG_HOME/systemd/user in dev mode; the package in release mode
	BaseRoot   Base = "root"   // system modules only; deployed by the package, never by apply
)

// Module is one directory with a module.toml. Its ID is its repo-relative directory
// ("desktop/apps/btop", "system/core/zram", "personal/claude" from an extension).
type Module struct {
	ID    string `toml:"-"`
	Dir   string `toml:"-"` // absolute
	Scope Scope  `toml:"-"`
	// Origin is the extension the module comes from, or "" for Overdrive's own.
	Origin string `toml:"-"`

	Summary string `toml:"summary"`
	Default bool   `toml:"default"`
	// Essential modules cannot be turned off (ADR 0021): the desktop does not work without them.
	// Honoured only for Overdrive's own modules, so an extension cannot lock itself on.
	Essential bool     `toml:"essential"`
	Requires  []string `toml:"requires"`
	// Replaces are the IDs this module had before a rename: update rewrites a host file that
	// still names them (host fix).
	Replaces []string          `toml:"replaces"`
	Packages Packages          `toml:"packages"`
	When     map[string]string `toml:"when"`
	Theme    []ThemeTarget     `toml:"theme"`
	// Binds and Scratchpads are what the module adds to the desktop (ADR 0017).
	Binds       []Bind       `toml:"binds"`
	Scratchpads []Scratchpad `toml:"scratchpads"`
	// Provides and Uses name the interfaces the module implements and calls, "lock@1" (ADR 0018).
	Provides []string   `toml:"provides"`
	Uses     []string   `toml:"uses"`
	Validate []Validate `toml:"validate"`
	Hooks    Hooks      `toml:"hooks"`
	// Units are the system units the module's package enables through a preset (system scope).
	Units []string `toml:"units"`
	// StartUnits, a subset of Units, are also started when the package is first installed, not
	// only at the next boot; upgrades leave a stopped one stopped.
	StartUnits []string `toml:"start_units"`
	// UserUnits are packaged user units (hypridle.service) apply enables with `systemctl --user`.
	UserUnits []string `toml:"user_units"`
	// Sources name entries of packaging/sources.toml (pinned downloads) the package ships.
	Sources []string `toml:"sources"`
	// LinkDirs are module directories ("config/quickshell/overdrive") deployed in dev mode as one
	// link instead of a link per file, for apps whose file watches lose replaced files.
	LinkDirs []string `toml:"link_dirs"`
}

type Packages struct {
	Repo      []string `toml:"repo"`
	AUR       []string `toml:"aur"`
	Conflicts []string `toml:"conflicts"`
}

type ThemeTarget struct {
	Template string `toml:"template"` // file in the module's theme/
	Dest     string `toml:"dest"`     // variable-led path, e.g. "$XDG_CONFIG_HOME/btop/themes/overdrive.theme"
}

type Validate struct {
	Glob string   `toml:"glob"` // module-relative
	Run  []string `toml:"run"`  // argv; "{}" is replaced by the file
}

type Hooks struct {
	PostApply []string `toml:"post_apply"`
	// AfterRender is a program in the module, run after every theme render (ADR 0014).
	AfterRender string `toml:"after_render"`
}

// File is one deployable file of a module.
type File struct {
	Module string      // module ID
	Base   Base        // which subdirectory it came from
	Rel    string      // path under that base, slash-separated ("btop/btop.conf")
	Src    string      // absolute source path in the module
	Mode   fs.FileMode // permission bits of the source
	Dir    bool        // a link_dirs directory, deployed as one link
	Origin string      // the module's extension, or "" for Overdrive's own
}

// Profile lists which modules a kind of machine gets.
type Profile struct {
	Name    string   `toml:"-"`
	Summary string   `toml:"summary"`
	Extends string   `toml:"extends"`
	Modules []string `toml:"modules"` // module IDs or patterns: "desktop/apps/*", "system/**"
	// Replaces are the names this profile had before a rename.
	Replaces []string `toml:"replaces"`
}

// Host is $XDG_CONFIG_HOME/overdrive/host.toml.
type Host struct {
	Schema   int            `toml:"schema"`
	Profile  string         `toml:"profile"`
	Mode     string         `toml:"mode"`     // "dev" or "release"
	Checkout string         `toml:"checkout"` // dev mode; "~/" is expanded against $HOME
	Enable   []string       `toml:"enable"`
	Disable  []string       `toml:"disable"`
	Hardware *hw.Info       `toml:"hardware"` // overrides detection when set
	Options  map[string]any `toml:"options"`
	// Extensions are git repos of user modules, by name (ADR 0014).
	Extensions map[string]HostExtension `toml:"extensions"`
	SSH        HostSSH                  `toml:"ssh"`
}

// HostSSH configures the SSH manager (ADR 0019).
type HostSSH struct {
	// Repos are folders the usage scan looks through for git remotes, besides the checkout and the
	// extension clones; "~/" is expanded against $HOME.
	Repos []string `toml:"repos"`
}

// HostExtension is where an extension comes from and where its clone lives.
type HostExtension struct {
	URL  string `toml:"url"`
	Path string `toml:"path"` // optional; "~/" is expanded against $HOME
}

// Repo is every module and profile in a checkout or in /usr/share/overdrive.
type Repo struct {
	Root     string
	Modules  map[string]*Module
	Profiles map[string]*Profile
	// Tolerant skips unknown keys in Overdrive's own module.toml and profiles, noting each in
	// Warnings: the installed build reading a dev checkout that a newer build added keys to.
	// Extensions stay strict: their API version covers keys they may use (ADR 0016).
	Tolerant bool
	Warnings []string
	// extensions are the extensions AddExtension loaded, modules or not.
	extensions map[string]bool
}

// Resolution is the module set a host gets, in dependency order (requirements first).
type Resolution struct {
	Enabled  []*Module
	Filtered []Filtered // in the profile but excluded by [when]
	Disabled []string   // removed by the host's disable list
}

type Filtered struct {
	Module *Module
	Reason string // the failing condition, e.g. "gpu = nvidia"
}
