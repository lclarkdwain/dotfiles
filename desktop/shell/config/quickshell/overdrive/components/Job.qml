// One command the UI runs and reports on: status idle, working, done or failed, the output's last lines,
// and how long it took. Callers that can tell progress set `progress` (0..100) from line(); -1 is unknown.
import QtQuick
import Quickshell.Io

Item {
    id: root

    property var command: []
    property string name: ""
    property string status: "idle"
    property int exitCode: 0
    property real progress: -1
    property var log: []
    property int keep: 200
    property double startedAt: 0
    property double endedAt: 0
    readonly property bool working: status === "working"
    readonly property double elapsed: endedAt > startedAt ? endedAt - startedAt : 0
    readonly property string lastLine: log.length > 0 ? log[log.length - 1] : ""

    signal line(string text)
    signal finished(bool ok)

    function run(cmd: var): void {
        if (working)
            return;
        if (cmd)
            command = cmd;
        log = [];
        progress = -1;
        exitCode = 0;
        startedAt = Date.now();
        endedAt = 0;
        status = "working";
        proc.command = command;
        proc.running = true;
    }

    function cancel(): void {
        if (working)
            proc.signal(15);
    }

    function reset(): void {
        if (!working)
            status = "idle";
    }

    function append(text: string): void {
        const next = log.concat([text]);
        log = next.length > keep ? next.slice(next.length - keep) : next;
        line(text);
    }

    Process {
        id: proc
        stdout: SplitParser { onRead: data => root.append(data) }
        stderr: SplitParser { onRead: data => root.append(data) }
        // a command that never starts sends no exit; without this the job would stay working
        onRunningChanged: if (!running)
            Qt.callLater(() => {
                if (root.working) {
                    root.append("could not start: " + root.command.join(" "));
                    root.exitCode = -1;
                    root.endedAt = Date.now();
                    root.status = "failed";
                    root.finished(false);
                }
            })
        onExited: (code, status) => {
            root.exitCode = code;
            root.endedAt = Date.now();
            root.status = code === 0 ? "done" : "failed";
            root.finished(code === 0);
        }
    }
}
