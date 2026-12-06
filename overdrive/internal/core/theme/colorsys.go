package theme

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The arithmetic below copies CPython's colorsys operation for operation, in the same order, so
// every result rounds the same way. float64() around a product stops Go fusing it into an FMA.

const (
	oneThird = 1.0 / 3.0
	oneSixth = 1.0 / 6.0
	twoThird = 2.0 / 3.0
)

// pymod is Python's float %: the result takes the divisor's sign.
func pymod(a, b float64) float64 {
	m := math.Mod(a, b)
	if m != 0 {
		if (b < 0) != (m < 0) {
			m += b
		}
	} else {
		m = math.Copysign(0, b)
	}
	return m
}

// pymin is Python's min(a, b): a unless b is smaller.
func pymin(a, b float64) float64 {
	if b < a {
		return b
	}
	return a
}

func rgbToHLS(r, g, b float64) (h, l, s float64) {
	maxc := math.Max(math.Max(r, g), b)
	minc := math.Min(math.Min(r, g), b)
	sumc := maxc + minc
	rangec := maxc - minc
	l = sumc / 2.0
	if minc == maxc {
		return 0.0, l, 0.0
	}
	if l <= 0.5 {
		s = rangec / sumc
	} else {
		s = rangec / (2.0 - maxc - minc)
	}
	rc := (maxc - r) / rangec
	gc := (maxc - g) / rangec
	bc := (maxc - b) / rangec
	switch {
	case r == maxc:
		h = bc - gc
	case g == maxc:
		h = 2.0 + rc - bc
	default:
		h = 4.0 + gc - rc
	}
	h = pymod(h/6.0, 1.0)
	return h, l, s
}

func hlsToRGB(h, l, s float64) (r, g, b float64) {
	if s == 0.0 {
		return l, l, l
	}
	var m2 float64
	if l <= 0.5 {
		m2 = float64(l * (1.0 + s))
	} else {
		m2 = l + s - float64(l*s)
	}
	m1 := float64(2.0*l) - m2
	return hlsV(m1, m2, h+oneThird), hlsV(m1, m2, h), hlsV(m1, m2, h-oneThird)
}

func hlsV(m1, m2, hue float64) float64 {
	hue = pymod(hue, 1.0)
	if hue < oneSixth {
		return m1 + float64(float64(float64(m2-m1)*hue)*6.0)
	}
	if hue < 0.5 {
		return m2
	}
	if hue < twoThird {
		return m1 + float64(float64((m2-m1)*(twoThird-hue))*6.0)
	}
	return m1
}

// hexByte is Python's int(s, 16) for one two-digit channel.
func hexByte(s string) (int, error) {
	n, err := strconv.ParseUint(s, 16, 8)
	if err != nil || len(s) != 2 {
		return 0, fmt.Errorf("%q is not a hex channel", s)
	}
	return int(n), nil
}

// channels reads #rrggbb; like the slicing it replaces, anything after six digits is ignored.
func channels(color string) ([3]int, error) {
	h := strings.TrimLeft(color, "#")
	var c [3]int
	if len(h) < 6 {
		return c, fmt.Errorf("%q is not a #rrggbb colour", color)
	}
	for i := range c {
		n, err := hexByte(h[2*i : 2*i+2])
		if err != nil {
			return c, fmt.Errorf("%q is not a #rrggbb colour", color)
		}
		c[i] = n
	}
	return c, nil
}

func hls(color string) (h, l, s float64, err error) {
	c, err := channels(color)
	if err != nil {
		return 0, 0, 0, err
	}
	h, l, s = rgbToHLS(float64(c[0])/255, float64(c[1])/255, float64(c[2])/255)
	return h, l, s, nil
}

// pyHex2 is f"{n:02x}", sign included in the width.
func pyHex2(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 16)
	width := 2
	if neg {
		width--
	}
	for len(s) < width {
		s = "0" + s
	}
	if neg {
		s = "-" + s
	}
	return s
}

func toHex(h, l, s float64) string {
	r, g, b := hlsToRGB(h, l, s)
	out := "#"
	for _, c := range []float64{r, g, b} {
		// Python's round() halves to even
		out += pyHex2(int64(math.RoundToEven(float64(c * 255))))
	}
	return out
}

func hue(color string) (float64, error) {
	h, _, _, err := hls(color)
	return float64(h * 360), err
}

func rehue(color string, newHue, sat float64) (string, error) {
	_, l, s, err := hls(color)
	if err != nil {
		return "", err
	}
	return toHex(pymod(newHue, 360)/360, l, pymin(1.0, float64(s*sat))), nil
}
