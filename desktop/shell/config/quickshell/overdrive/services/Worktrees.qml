pragma Singleton
// Git repositories under Config.dev.roots that have uncommitted changes or unpushed commits, most recently
// touched first. Ahead/behind is against the last fetch; nothing here touches the network.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    readonly property bool active: viewers > 0

    readonly property var roots: (Config.dev.roots || []).map(r => r.replace(/^~(?=\/|$)/, Quickshell.env("HOME")))
    // [{ name, path, branch, changed, ahead, behind }]
    property var repos: []
    property int scanned: 0
    property bool ready: false

    Process {
        id: scan
        // .git is a directory, or a file in a linked worktree; the index's mtime says when it was last used
        command: ["nice", "-n", "10", "sh", "-c", `
            for root in "$@"; do find "$root" -maxdepth 3 -name .git -prune 2>/dev/null; done | while IFS= read -r g; do
                r=\${g%/.git}
                echo scanned
                s=$(git -C "$r" --no-optional-locks status --porcelain=v2 --branch 2>/dev/null) || continue
                head=$(printf '%s\\n' "$s" | sed -n 's/^# branch.head //p')
                ab=$(printf '%s\\n' "$s" | sed -n 's/^# branch.ab //p')
                ahead=$(printf '%s' "$ab" | sed -n 's/^+\\([0-9]*\\).*/\\1/p')
                behind=$(printf '%s' "$ab" | sed -n 's/.* -\\([0-9]*\\)$/\\1/p')
                changed=$(printf '%s\\n' "$s" | grep -vc '^#')
                [ "$changed" -gt 0 ] || [ "\${ahead:-0}" -gt 0 ] || [ "\${behind:-0}" -gt 0 ] || continue
                index=$(git -C "$r" rev-parse --absolute-git-dir 2>/dev/null)/index
                printf 'repo\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\n' "$(stat -c %Y "$index" 2>/dev/null || echo 0)" "$r" "$head" "$changed" "\${ahead:-0}" "\${behind:-0}"
            done`, "sh", ...root.roots]
        stdout: StdioCollector {
            onStreamFinished: {
                const lines = text.trim().split("\n");
                root.scanned = lines.filter(l => l === "scanned").length;
                root.repos = lines.filter(l => l.startsWith("repo\t")).map(l => l.split("\t"))
                    .sort((a, b) => parseInt(b[1]) - parseInt(a[1]))
                    .map(f => ({ path: f[2], name: f[2].split("/").pop(), branch: f[3], changed: parseInt(f[4]), ahead: parseInt(f[5]), behind: parseInt(f[6]) }));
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
