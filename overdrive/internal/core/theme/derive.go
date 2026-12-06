package theme

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
)

type role struct{ section, key string }

// Roles that follow a scheme's hues; everything else (glitch, warn, alert, red, green...) keeps its colour.
var neutral = roles(
	"ui", "bg", "surface", "line", "selection", "raised", "mantle", "crust", "dim", "muted", "fg_soft", "fg",
	"", "ansi", "color0", "color7", "color8",
	"", "syntax", "keyword", "property", "comment", "operator", "special",
	"", "shell", "text", "label",
)

// Text roles get half the tint, so labels and body text stay near-neutral on any hue.
var textRoles = map[string]bool{"dim": true, "muted": true, "fg_soft": true, "fg": true, "color7": true,
	"comment": true, "operator": true, "text": true, "label": true}

var accentRoles = roles("ui", "accent", "accent_hi", "", "ansi", "color6", "color14", "", "syntax", "function", "", "shell", "strong")

// roles reads "section", keys..., "" groups.
func roles(words ...string) []role {
	var out []role
	section := ""
	for _, w := range words {
		switch {
		case w == "":
			section = ""
		case section == "":
			section = w
		default:
			out = append(out, role{section, w})
		}
	}
	return out
}

// Derive is the base scheme with its accent moved to accent degrees and its surfaces to
// baseHue (nil: the base's own offset from its accent). A nil accent is mono. Lightness is
// kept, so contrast stays what the base scheme was tuned for.
func Derive(base *Scheme, accent, baseHue *float64) (*Scheme, error) {
	if accent == nil {
		return derive(base, 0, 0, 0, 0)
	}
	if baseHue != nil {
		return derive(base, *accent, *baseHue, 1.0, 1.0)
	}
	bg, err := base.get("ui", "bg")
	if err != nil {
		return nil, err
	}
	acc, err := base.get("ui", "accent")
	if err != nil {
		return nil, err
	}
	hb, err := hue(bg)
	if err != nil {
		return nil, err
	}
	ha, err := hue(acc)
	if err != nil {
		return nil, err
	}
	return derive(base, *accent, *accent+hb-ha, 1.0, 1.0)
}

func derive(base *Scheme, accentHue, baseHue, neutralSat, accentSat float64) (*Scheme, error) {
	out := base.clone()
	recolour := func(rs []role, h float64, sat func(string) float64) error {
		for _, r := range rs {
			v, err := base.get(r.section, r.key)
			if err != nil {
				return err
			}
			c, err := rehue(v, h, sat(r.key))
			if err != nil {
				return fmt.Errorf("%s.%s: %w", r.section, r.key, err)
			}
			out.set(r.section, r.key, c)
		}
		return nil
	}
	err := recolour(neutral, baseHue, func(key string) float64 {
		if textRoles[key] {
			return float64(neutralSat * 0.5)
		}
		return neutralSat
	})
	if err != nil {
		return nil, err
	}
	if err := recolour(accentRoles, accentHue, func(string) float64 { return accentSat }); err != nil {
		return nil, err
	}
	glitch, err := out.get("ui", "glitch")
	if err != nil {
		return nil, err
	}
	// the two glitch channels must read as different colours
	if accentSat != 0 {
		hg, err := hue(glitch)
		if err != nil {
			return nil, fmt.Errorf("ui.glitch: %w", err)
		}
		if math.Abs(pymod(accentHue-hg+180, 360)-180) < 60 {
			glitch = "#5ef6ff"
			out.set("ui", "glitch", glitch)
		}
	}
	// headings wear the glitch colour
	out.set("shell", "head", glitch)
	// the system sign is the accent; mono greys out every sign
	if signs := out.Table("sign"); signs != nil {
		for _, k := range signs.Keys() {
			v, _ := base.get("sign", k)
			if accentSat == 0 {
				if v, err = rehue(v, 0, 0); err != nil {
					return nil, fmt.Errorf("sign.%s: %w", k, err)
				}
			}
			signs.Set(k, v)
		}
	} else {
		return nil, fmt.Errorf("scheme has no [sign] table")
	}
	acc, _ := out.get("ui", "accent")
	out.set("sign", "system", acc)
	return out, nil
}

// away pushes hue h at least width degrees from center, so the accent never passes for warn or alert.
func away(h, center, width float64) float64 {
	d := pymod(h-center+180, 360) - 180
	if math.Abs(d) >= width {
		return h
	}
	if d >= 0 {
		return center + width
	}
	return center - width
}

var histogramLine = regexp.MustCompile(`(?m)^` + pyWS + `*([0-9]+):.*?(#[0-9A-Fa-f]{6})`)

type count struct {
	n int64
	c string
}

// less is Python's tuple order on (n, colour).
func (a count) less(b count) bool { return a.n < b.n || (a.n == b.n && a.c < b.c) }

// Dynamic builds the wallpaper's scheme from `magick ... -format %c histogram:info:-` output:
// surfaces from the dominant colour, the accent from the most vivid one.
func Dynamic(histogram string, base *Scheme) (*Scheme, error) {
	var colours []count
	var total int64
	for _, m := range histogramLine.FindAllStringSubmatch(histogram, -1) {
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("histogram count %q: %w", m[1], err)
		}
		colours = append(colours, count{n, m[2]})
		total += n
	}
	if len(colours) == 0 {
		return nil, fmt.Errorf("magick reported no colours")
	}
	if total == 0 {
		total = 1
	}
	dominant := colours[0]
	for _, c := range colours[1:] {
		if dominant.less(c) {
			dominant = c
		}
	}
	_, _, domS, _ := hls(dominant.c)
	baseHue, _ := hue(dominant.c)
	// a grey wallpaper keeps the surfaces close to neutral
	neutralSat := 0.3 + float64(0.7*pymin(1.0, domS/0.3))

	type weighted struct {
		w float64
		c string
	}
	var best *weighted
	for _, c := range colours {
		_, l, s, _ := hls(c.c)
		if !(s > 0.2 && 0.2 < l && l < 0.85) {
			continue
		}
		// math.Pow may differ from C pow() in the last bit; it only decides near-exact ties
		v := weighted{float64(s * math.Pow(float64(c.n)/float64(total), 0.4)), c.c}
		if best == nil || best.w < v.w || (best.w == v.w && best.c < v.c) {
			best = &v
		}
	}
	accentHue := baseHue
	if best != nil {
		accentHue, _ = hue(best.c)
	}
	for _, key := range []string{"warn", "alert"} {
		fixed, err := base.get("ui", key)
		if err != nil {
			return nil, err
		}
		hf, err := hue(fixed)
		if err != nil {
			return nil, fmt.Errorf("ui.%s: %w", key, err)
		}
		accentHue = away(accentHue, hf, 24)
	}
	return derive(base, accentHue, baseHue, neutralSat, 1.0)
}
