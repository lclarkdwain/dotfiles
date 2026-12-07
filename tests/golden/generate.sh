#!/bin/sh
# Regenerates expected/ by running the Python reference in a throwaway HOME. External commands
# are stubs that only log, so the live theme is never rendered or reloaded.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
src=$(cd "$here/../.." && pwd)/desktop/theme/config/overdrive
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The reference reads templates/ and targets.toml; build both from the modules' [[theme]] entries.
python3 - "$here/../.." "$work/theme" <<'PY'
import pathlib, sys, tomllib
repo, out = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
(out / "templates").mkdir(parents=True)
outputs = {}
for mt in sorted(repo.glob("desktop/**/module.toml")):
    for th in tomllib.loads(mt.read_text()).get("theme", []):
        (out / "templates" / th["template"]).write_bytes((mt.parent / "theme" / th["template"]).read_bytes())
        outputs.setdefault(th["template"], []).append(th["dest"].removeprefix("$XDG_CONFIG_HOME/"))
lines = ['"%s" = [%s]' % (k, ", ".join('"%s"' % o for o in v)) for k, v in outputs.items()]
(out / "targets.toml").write_text("\n".join(lines) + "\n")
PY

mkdir -p "$work/stubs"
# shellcheck disable=SC2016 # the stubs expand their own variables when they run
for c in hyprctl kitty pkill killall notify-send systemctl; do
	printf '#!/bin/sh\necho "%s $*" >>"$STUBLOG"\n' "$c" >"$work/stubs/$c"
done
# shellcheck disable=SC2016
printf '#!/bin/sh\ncat "$HIST"\n' >"$work/stubs/magick"
chmod +x "$work/stubs"/*
export STUBLOG="$work/stubs.log"
: >"$STUBLOG"

# run CASE [HIST] -- ARGS: render one case into a fresh home and record what it wrote
run() {
	case=$1 hist=$2
	shift 2
	home="$work/$case"
	mkdir -p "$home/.config/overdrive" "$home/.local/state/overdrive"
	cp -R "$src/schemes" "$work/theme/templates" "$work/theme/targets.toml" "$home/.config/overdrive/"
	[ -z "${extra:-}" ] || cp "$extra" "$home/.config/overdrive/schemes/"
	: >"$home/wallpaper.jpg"
	ln -s "$home/wallpaper.jpg" "$home/.local/state/overdrive/wallpaper"
	env -u HYPRLAND_INSTANCE_SIGNATURE -u WAYLAND_DISPLAY \
		HOME="$home" XDG_CONFIG_HOME="$home/.config" XDG_STATE_HOME="$home/.local/state" \
		XDG_CACHE_HOME="$home/.cache" XDG_DATA_HOME="$home/.local/share" \
		HIST="$hist" PATH="$work/stubs:/usr/bin" \
		python3 "$here/reference/overdrive-theme" "$@" --no-reload >/dev/null
	out="$here/expected/$case"
	rm -rf "$out"
	mkdir -p "$out"
	(cd "$home" && find .config .local/state -type f ! -path '.config/overdrive/templates/*' \
		! -path '.config/overdrive/targets.toml' ! -path '.config/overdrive/schemes/*' ! -name 'wallpaper' -print0 |
		sort -z | xargs -0 sha256sum) >"$out/sha256"
	cp "$home/.local/state/overdrive/palette.json" "$out/"
}

for f in "$src"/schemes/*.toml; do
	name=$(basename "$f" .toml)
	run "scheme-$name" /dev/null --scheme "$name"
done
for h in "$here"/histograms/*.txt; do
	run "dynamic-$(basename "$h" .txt)" "$h" --scheme dynamic
done
# new NAME HUE [BASE]: write the scheme in a scratch home, then render it like any other
newcase() {
	case=$1 name=$2
	shift
	scratch="$work/new-$name"
	mkdir -p "$scratch/.config/overdrive"
	cp -R "$src/schemes" "$scratch/.config/overdrive/"
	env -u HYPRLAND_INSTANCE_SIGNATURE HOME="$scratch" XDG_CONFIG_HOME="$scratch/.config" \
		XDG_STATE_HOME="$scratch/.local/state" PATH="$work/stubs:/usr/bin" \
		python3 "$here/reference/overdrive-theme" --new "$@" >/dev/null
	extra="$scratch/.config/overdrive/schemes/$name.toml"
	run "$case" /dev/null --scheme "$name"
	cp "$extra" "$here/expected/$case/scheme.toml"
	extra=
}
newcase new-0 hue0 0
newcase new-95 hue95 95.5
newcase new-200-base180 hue200 200 180
newcase new-330 hue330 330
newcase new-mono greys mono

if [ -s "$STUBLOG" ]; then
	echo "generate: the reference called external commands:" >&2
	cat "$STUBLOG" >&2
	exit 1
fi
echo "expected/ regenerated"
