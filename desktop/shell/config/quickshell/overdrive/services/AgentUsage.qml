pragma Singleton
// How much memory and CPU agents use, from `overdrive agent usage`. Read only while a page of the agents window shows it
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // { agents: [{ chat, memory, cpu }], memory, limit, cpu }, null when it cannot be told
    property var now: null
    readonly property bool wanted: Agents.open && Agents.showing && (Agents.page === "overview" || Agents.page.startsWith("chat:"))

    // "" when nothing of it runs
    function of(id: string): string {
        const a = now?.agents.find(a => a.chat === id);
        return a ? gb(a.memory) + " MEMORY · " + a.cpu + "% CPU" : "";
    }
    function gb(bytes: real): string {
        return (bytes / (1 << 30)).toFixed(1) + " GB";
    }

    Timer { interval: 4000; repeat: true; triggeredOnStart: true; running: root.wanted; onTriggered: read.running = true }
    Process {
        id: read
        command: ["overdrive", "--json", "agent", "usage"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Agents.parse(text);
                root.now = env?.exit === 0 ? env.data : null;
            }
        }
    }
}
