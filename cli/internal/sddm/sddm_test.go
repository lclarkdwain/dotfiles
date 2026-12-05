package sddm

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func TestThemeConf(t *testing.T) {
	in := `# a comment
[General]
Font="Rajdhani"
RoundCorners="0"
HeaderTextColor="#ff4fae"
BackgroundColor=#08060F
WarningColor="red"
Background="/etc/shadow"
MainScript="evil.qml"
Font2="x"
LoginButtonTextColor="#08060f"; rm -rf /
`
	out, skipped := ThemeConf([]byte(in))
	want := `[General]
Background="Backgrounds/overdrive"
BackgroundColor="#08060F"
Font="Rajdhani"
HeaderTextColor="#ff4fae"
RoundCorners="0"
`
	if string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	if got := strings.Join(skipped, ","); got != "WarningColor,Background,MainScript,Font2,LoginButtonTextColor" {
		t.Errorf("skipped = %s", got)
	}
}

func TestThemeConfRejectsQuotesInFont(t *testing.T) {
	out, _ := ThemeConf([]byte(`Font="A"B"` + "\n"))
	if strings.Contains(string(out), "Font") {
		t.Errorf("kept a font with a quote:\n%s", out)
	}
}

func encode(t *testing.T, w, h int, asPNG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReencode(t *testing.T) {
	for _, asPNG := range []bool{false, true} {
		out, err := Reencode(bytes.NewReader(encode(t, 64, 32, asPNG)))
		if err != nil {
			t.Fatalf("png=%v: %v", asPNG, err)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
		if err != nil || format != "jpeg" || cfg.Width != 64 || cfg.Height != 32 {
			t.Errorf("png=%v: got %s %dx%d, %v", asPNG, format, cfg.Width, cfg.Height, err)
		}
	}
}

func TestReencodeRefuses(t *testing.T) {
	big := make([]byte, MaxImageBytes+10)
	copy(big, encode(t, 8, 8, true))
	cases := map[string][]byte{
		"text":      []byte("root:x:0:0:root:/root:/bin/bash\n"),
		"empty":     nil,
		"too large": big,
		"too wide":  encode(t, MaxSide+1, 1, true),
		"truncated": encode(t, 64, 64, true)[:40],
	}
	for name, data := range cases {
		if _, err := Reencode(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
