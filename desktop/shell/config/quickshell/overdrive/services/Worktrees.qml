pragma Singleton
// Git repositories and worktrees under Config.dev.roots that have uncommitted changes, unpushed commits or are
// behind, most recently used first. Ahead/behind is against the last fetch; nothing here touches the network.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    readonly property bool active: viewers > 0

    readonly property var roots: (Config.dev.roots || []).map(r => r.replace(/^~(?=\/|$)/, Quickshell.env("HOME")))
    // [{ name, path, branch, changed, ahead, behind, used (s since epoch), common (the shared .git dir, the same
    // for a repo and its worktrees), unpushed (commits on no remote; 0 for a repo without remotes), oldest
    // (when the oldest of those was made, s since epoch) }]
    property var repos: []
    property int scanned: 0
    property bool ready: false

    Process {
        id: scan
        // .git is a directory, or a file in a linked worktree; the index's mtime says when it was last used
        // in a scope of its own: git reads every tracked file, and that cache would fill the shell's memory cap
        command: ["systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=MemoryHigh=512M", "nice", "-n", "10", "sh", "-c", `
            for root in "$@"; do find "$root" -maxdepth 3 -name .git -prune 2>/dev/null; done | while IFS= read -r g; do
                r=\${g%/.git}
                echo scanned
                s=$(git -C "$r" --no-optional-locks status --porcelain=v2 --branch 2>/dev/null) || continue
                head=$(printf '%s\\n' "$s" | sed -n 's/^# branch.head //p')
                ab=$(printf '%s\\n' "$s" | sed -n 's/^# branch.ab //p')
                ahead=$(printf '%s' "$ab" | sed -n 's/^+\\([0-9]*\\).*/\\1/p')
                behind=$(printf '%s' "$ab" | sed -n 's/.* -\\([0-9]*\\)$/\\1/p')
                changed=$(printf '%s\\n' "$s" | grep -vc '^#')
                unpushed=0; oldest=0
                if [ -n "$(git -C "$r" remote 2>/dev/null)" ]; then
                    unpushed=$(git -C "$r" rev-list --count HEAD --not --remotes 2>/dev/null || echo 0)
                    [ "$unpushed" -gt 0 ] && oldest=$(git -C "$r" log --format=%ct HEAD --not --remotes 2>/dev/null | tail -n1)
                fi
                [ "$changed" -gt 0 ] || [ "\${ahead:-0}" -gt 0 ] || [ "\${behind:-0}" -gt 0 ] || [ "$unpushed" -gt 0 ] || continue
                index=$(git -C "$r" rev-parse --absolute-git-dir 2>/dev/null)/index
                common=$(git -C "$r" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)
                printf 'repo\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\n' "$(stat -c %Y "$index" 2>/dev/null || echo 0)" "$r" "$head" "$changed" "\${ahead:-0}" "\${behind:-0}" "$common" "$unpushed" "\${oldest:-0}"
            done`, "sh", ...root.roots]
        stdout: StdioCollector {
            onStreamFinished: {
                const lines = text.trim().split("\n");
                root.scanned = lines.filter(l => l === "scanned").length;
                root.repos = lines.filter(l => l.startsWith("repo\t")).map(l => l.split("\t"))
                    .sort((a, b) => parseInt(b[1]) - parseInt(a[1]))
                    .map(f => ({ path: f[2], name: f[2].split("/").pop(), branch: f[3], changed: parseInt(f[4]), ahead: parseInt(f[5]), behind: parseInt(f[6]), used: parseInt(f[1]), common: f[7] || f[2] + "/.git", unpushed: parseInt(f[8]) || 0, oldest: parseInt(f[9]) || 0 }));
                root.ready = true;
            }
        }
    }

    Timer {
        // a scan of ~30 repos takes a few seconds of CPU
        interval: 180000
        running: root.active && root.roots.length > 0
        repeat: true
        triggeredOnStart: true
        onTriggered: scan.running = true
    }
}
