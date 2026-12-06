package ssh

import (
	"fmt"
	"os"
	"strings"

	"overdrive/internal/core/fsops"
)

// Block is one top-level Host or Match section of a config file, by line index [Start, End).
type Block struct {
	Names      []string // the Host line's names; nil for Match
	Start, End int
}

// Blocks splits config text into its Host and Match sections. A section runs to the next one;
// blank and comment lines just before the next section are left out, since they usually head it.
func Blocks(text string) (lines []string, blocks []Block) {
	lines = strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	cur := -1
	closeAt := func(end int) {
		if cur < 0 {
			return
		}
		for end > blocks[cur].Start+1 {
			t := strings.TrimSpace(lines[end-1])
			if t != "" && !strings.HasPrefix(t, "#") {
				break
			}
			end--
		}
		blocks[cur].End = end
	}
	for i, l := range lines {
		key, args := directive(l)
		if key != "host" && key != "match" {
			continue
		}
		closeAt(i)
		b := Block{Start: i}
		if key == "host" {
			b.Names = args
		}
		blocks = append(blocks, b)
		cur = len(blocks) - 1
	}
	closeAt(len(lines))
	return lines, blocks
}

// FindBlock is the Host section that names exactly alias and nothing else.
func FindBlock(text, alias string) (lines []string, b Block, ok bool) {
	lines, blocks := Blocks(text)
	for _, b := range blocks {
		if len(b.Names) == 1 && b.Names[0] == alias {
			return lines, b, true
		}
	}
	return lines, Block{}, false
}

// CutBlock removes alias's section from file and returns its text. It refuses a section that
// names more than this alias, which the user would have to split by hand.
func CutBlock(file, alias string) (string, error) {
	old, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	lines, b, ok := FindBlock(string(old), alias)
	if !ok {
		return "", fmt.Errorf("%s has no section for exactly Host %s", file, alias)
	}
	cut := strings.Join(lines[b.Start:b.End], "")
	start := b.Start
	if start > 0 && strings.TrimSpace(lines[start-1]) == "" {
		start--
	}
	rest := strings.Join(lines[:start], "") + strings.Join(lines[b.End:], "")
	st, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	return cut, fsops.WriteFile(file, []byte(rest), st.Mode().Perm())
}

// AppendText adds a section to Overdrive's own file, as AddBlock does for one it writes.
func AppendText(sshDir, section string) error {
	file := ownPath(sshDir)
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	s := string(old)
	if s == "" {
		s = ownHeader
	}
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	if !strings.HasSuffix(section, "\n") {
		section += "\n"
	}
	if err := os.MkdirAll(dirOf(file), 0o700); err != nil {
		return err
	}
	return fsops.WriteFile(file, []byte(s+"\n"+section), 0o600)
}

// IdentityFileOf reads the IdentityFile lines of an alias's section in Overdrive's file.
func IdentityFileOf(sshDir, alias string) ([]string, bool) {
	b, err := os.ReadFile(ownPath(sshDir))
	if err != nil {
		return nil, false
	}
	lines, blk, ok := FindBlock(string(b), alias)
	if !ok {
		return nil, false
	}
	var files []string
	for _, l := range lines[blk.Start+1 : blk.End] {
		if key, args := directive(l); key == "identityfile" && len(args) == 1 {
			files = append(files, args[0])
		}
	}
	return files, true
}

// SetIdentityFile points alias's section in Overdrive's file at one key.
func SetIdentityFile(sshDir, alias, key string) error {
	file := ownPath(sshDir)
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	lines, blk, ok := FindBlock(string(b), alias)
	if !ok {
		return fmt.Errorf("%s is not in Overdrive's file", alias)
	}
	var out []string
	out = append(out, lines[:blk.Start+1]...)
	done := false
	for _, l := range lines[blk.Start+1 : blk.End] {
		if k, _ := directive(l); k == "identityfile" {
			if !done {
				out = append(out, "  IdentityFile "+key+"\n")
				done = true
			}
			continue
		}
		out = append(out, l)
	}
	if !done {
		out = append(out, "  IdentityFile "+key+"\n")
	}
	out = append(out, lines[blk.End:]...)
	return fsops.WriteFile(file, []byte(strings.Join(out, "")), 0o600)
}
