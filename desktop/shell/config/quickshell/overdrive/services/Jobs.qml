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
    signal rendered(string scheme, bool ok)
    // a quick action ended; why is its last line of output, or its exit code
    signal acted(int id, string label, bool ok, string why)

    // the last ended action a page showed the outcome of
    property int seen: 0
    property int count: 0

    // run a quick command and report how it ended: to the page that asked, else a failure is a notification.
    // okCodes are the exit codes that mean success
    function act(label: string, command: var, okCodes: var): int {
        count += 1;
        const p = action.createObject(root, { ident: count, label: label, command: command, okCodes: okCodes || [0] });
        p.running = true;
        return count;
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

    function render(scheme: string): void {
        if (theme.running)
            return;
        theme.scheme = scheme;
        theme.running = true;
    }

    Process {
        id: modules
        stdout: StdioCollector { onStreamFinished: root.applied(text) }
    }

    Process {
        id: theme
        property string scheme: ""
        command: ["overdrive", "theme", "render", "--scheme", scheme]
        onExited: code => root.rendered(scheme, code === 0)
    }
}
