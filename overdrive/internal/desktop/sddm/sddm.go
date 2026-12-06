// Package sddm turns a user's colours and wallpaper into data the login screen can trust: the
// greeter runs before anyone logs in, so nothing it parses may come from the user unchecked.
package sddm

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // registers the PNG decoder
	"io"
	"regexp"
	"sort"
	"strings"
)

// Limits on the wallpaper the greeter is given.
const (
	MaxImageBytes = 32 << 20
	MaxSide       = 8192
)

// Background is the theme-relative path the package links to the synced image.
const Background = "Backgrounds/overdrive"

var (
	hexColour = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	fontName  = regexp.MustCompile(`^[A-Za-z0-9 -]{1,64}$`)
	number    = regexp.MustCompile(`^[0-9]{1,3}$`)
)

// colourKeys are the keys desktop/theme's sddm.conf template writes, besides Font and RoundCorners.
var colourKeys = map[string]bool{
	"HeaderTextColor": true, "DateTextColor": true, "TimeTextColor": true,
	"FormBackgroundColor": true, "BackgroundColor": true, "DimBackgroundColor": true,
	"LoginFieldBackgroundColor": true, "PasswordFieldBackgroundColor": true,
	"LoginFieldTextColor": true, "PasswordFieldTextColor": true,
	"UserIconColor": true, "PasswordIconColor": true, "PlaceholderTextColor": true,
	"WarningColor": true, "LoginButtonTextColor": true, "LoginButtonBackgroundColor": true,
	"SystemButtonsIconsColor": true, "SessionButtonTextColor": true,
	"VirtualKeyboardButtonTextColor": true, "DropdownTextColor": true,
	"DropdownSelectedBackgroundColor": true, "DropdownBackgroundColor": true,
	"HighlightTextColor": true, "HighlightBackgroundColor": true, "HighlightBorderColor": true,
	"HoverUserIconColor": true, "HoverPasswordIconColor": true,
	"HoverSystemButtonsIconsColor": true, "HoverSessionButtonTextColor": true,
	"HoverVirtualKeyboardButtonTextColor": true,
}

func valid(key, val string) bool {
	switch {
	case colourKeys[key]:
		return hexColour.MatchString(val)
	case key == "Font":
		return fontName.MatchString(val)
	case key == "RoundCorners":
		return number.MatchString(val)
	}
	return false
}

// ThemeConf builds theme.conf.user from the user's sddm.conf: known keys with well-formed
// values are kept, everything else is dropped and named in skipped.
func ThemeConf(colours []byte) (out []byte, skipped []string) {
	kept := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(colours))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			val = val[1 : len(val)-1]
		}
		if !ok || !valid(key, val) {
			skipped = append(skipped, key)
			continue
		}
		kept[key] = val
	}
	keys := make([]string, 0, len(kept))
	for k := range kept {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("[General]\n")
	fmt.Fprintf(&b, "Background=%q\n", Background)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%q\n", k, kept[k])
	}
	return []byte(b.String()), skipped
}

// Reencode reads a JPEG or PNG and returns it as a new JPEG, so the greeter's image decoder
// never sees the user's bytes.
func Reencode(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxImageBytes {
		return nil, fmt.Errorf("image is over %d MiB", MaxImageBytes>>20)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("not a JPEG or PNG image: %w", err)
	}
	if format != "jpeg" && format != "png" {
		return nil, fmt.Errorf("%s images are not accepted", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil, fmt.Errorf("image is %dx%d; the limit is %dx%d", cfg.Width, cfg.Height, MaxSide, MaxSide)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	if out.Len() == 0 {
		return nil, errors.New("encoder wrote nothing")
	}
	return out.Bytes(), nil
}
