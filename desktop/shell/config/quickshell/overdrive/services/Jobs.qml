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
