pragma Singleton
// The git repositories and worktrees under Config.dev.roots, and Overdrive's own checkout, for the launcher:
// most recently used first. Only looks at file names and times, so it is cheap enough to run at each opening.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // [{ name, path, short (with ~), of (the main repo's name, for a worktree), used (s since epoch) }]
    property var list: []

    function refresh(): void {
        scan.running = true;
    }

    // $EDITOR on the project, in a terminal: the usual one, or the one given
    function edit(p: var, inTerminal: var): void {
        run(p, "exec ${VISUAL:-${EDITOR:-vi}} .", inTerminal);
    }
    function terminal(p: var, inTerminal: var): void {
        run(p, "exec \"${SHELL:-sh}\"", inTerminal);
    }
    function run(p: var, what: string, inTerminal: var): void {
        Jobs.openApart(p.name, [...(inTerminal || Config.terminal), "sh", "-c", "cd -- \"$1\" && " + what, "sh", p.path]);
    }

    Process {
        id: scan
        // a worktree's .git is a file that names its folder inside the main repo's; the index's time is the last use
        command: ["sh", "-c", `
            self=$(git -C "$1" rev-parse --show-toplevel 2>/dev/null); shift
            { [ -n "$self" ] && printf '%s/.git\\n' "$self"; find "$@" -maxdepth 3 -name .git -prune 2>/dev/null; } | while IFS= read -r g; do
                main=; dir=$g
                if [ -f "$g" ]; then
                    IFS= read -r dir < "$g"; dir=\${dir#gitdir: }
                    case $dir in */.git/worktrees/*) main=\${dir%/.git/worktrees/*} ;; esac
                fi
                printf '%s\\t%s\\t%s\\n' "$(stat -c %Y "$dir/index" 2>/dev/null || echo 0)" "\${g%/.git}" "\${main##*/}"
            done`, "sh", Quickshell.shellDir, ...(Config.dev.roots || []).map(r => r.replace(/^~(?=\/|$)/, Quickshell.env("HOME")))]
        stdout: StdioCollector {
            onStreamFinished: {
                const seen = new Set(), home = Quickshell.env("HOME") + "/";
                const next = text.split("\n").map(l => l.split("\t")).filter(f => f.length === 3 && !seen.has(f[1]) && seen.add(f[1]))
                    .map(f => ({ name: f[1].split("/").pop(), path: f[1], short: f[1].startsWith(home) ? "~/" + f[1].slice(home.length) : f[1], of: f[2], used: parseInt(f[0]) || 0 }))
                    .sort((a, b) => b.used - a.used);
                // the same list again would put the launcher's pick back at the top
                if (JSON.stringify(next) !== JSON.stringify(root.list))
                    root.list = next;
            }
        }
    }
}
