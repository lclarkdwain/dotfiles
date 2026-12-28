pragma Singleton
// Runs that must outlive the page that started them: a page's own Process is killed when the page closes
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    readonly property alias applying: modules.running
    readonly property alias rendering: theme.running

    signal applied(string output)
    // set by the MODULES page when it takes an apply's outcome; without it, a failure is a notification
    property bool appliedSeen: false
    signal rendered(string scheme, bool ok)
    // a quick action ended; why is its last line of output, or its exit code
    signal acted(int id, string label, bool ok, string why)

    // the last ended action a page showed the outcome of
    property int seen: 0
    property int count: 0

    // run a quick command and report how it ended: to the page that asked, else a failure is a notification.
    // okCodes are the exit codes that mean success
    function act(label: string, command: var, okCodes: var, folder: var): int {
        count += 1;
        const p = action.createObject(root, { ident: count, label: label, command: command, okCodes: okCodes || [0], workingDirectory: folder || Quickshell.env("HOME") });
        p.running = true;
        return count;
    }

    // start an app or a terminal and leave it running; one that is missing or fails within two seconds is reported
    function open(name: string, command: var, folder: var): void {
        act("Opening " + name, ["sh", "-c", 'command -v -- "$1" >/dev/null || { echo "$1 is not installed" >&2; exit 127; }\n'
            + 'log=$(mktemp) || exit; setsid "$@" </dev/null >/dev/null 2>"$log" & pid=$!\n'
            + 'for _ in 1 2 3 4 5 6 7 8 9 10; do sleep 0.2; kill -0 $pid 2>/dev/null || { wait $pid; code=$?; [ $code = 0 ] || tail -n 1 "$log" >&2; rm -f "$log"; exit $code; }; done\n'
            + 'rm -f "$log"', "sh", ...command], [0], folder);
    }

    // the same in a systemd scope of its own: left in the shell's, it would end with the shell and use up its memory limit
    function openApart(name: string, command: var): void {
        open(name, ["uwsm", "app", "-p", "OOMPolicy=continue", "--", ...command]);
    }

    function terminal(command: var): void {
        openApart("a terminal", [...Config.promptTerminal, ...command]);
    }

    function notify(label: string, why: string): void {
        Quickshell.execDetached(["notify-send", "-a", "overdrive", "-u", "critical", "--", label + " failed", why]);
    }

    function end(p: var, ok: bool, why: string): void {
        if (p.ended)
            return;
        p.ended = true;
        acted(p.ident, p.label, ok, why);
        if (!ok && seen !== p.ident)
            notify(p.label, why);
        p.destroy();
    }

    Component {
        id: action

        Process {
            id: proc
            property int ident: 0
            property string label: ""
            property var okCodes: [0]
            property bool ended: false

            stdout: StdioCollector { id: out }
            stderr: StdioCollector { id: err }
            onExited: code => {
                const last = t => t.trim().split("\n").pop();
                root.end(proc, okCodes.includes(code), last(err.text) || last(out.text) || "exit code " + code);
            }
            // a command that never starts sends no exit
            onRunningChanged: if (!running)
                Qt.callLater(() => {
                    if (proc)
                        root.end(proc, false, "could not start " + proc.command[0]);
                })
        }
    }

    function applyModules(command: var): void {
        if (modules.running)
            return;
        modules.command = command;
        modules.running = true;
    }

    function endApply(text: string): void {
        appliedSeen = false;
        applied(text);
        if (appliedSeen)
            return;
        let env = null;
        // the envelope is all of the output, or its last line after events
        for (const s of [text, text.trim().split("\n").pop()]) {
            try {
                env = env || JSON.parse(s);
            } catch (e) {}
        }
        if (!env || env.exit !== 0)
            notify("Applying the modules", (env && env.messages || []).filter(m => m.level === "error").map(m => m.text).join("\n") || "Open Overdrive > Modules to try again");
    }

    function render(scheme: string): void {
        if (theme.running)
            return;
        theme.scheme = scheme;
        theme.running = true;
    }

    Process {
        id: modules
        stdout: StdioCollector { onStreamFinished: root.endApply(text) }
    }

    Process {
        id: theme
        property string scheme: ""
        command: ["overdrive", "theme", "render", "--scheme", scheme]
        onExited: code => root.rendered(scheme, code === 0)
    }
}
