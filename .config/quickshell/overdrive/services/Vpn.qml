pragma Singleton
// NetworkManager VPN and WireGuard connections; refreshed while something shows them
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    // [{ name, active }]
    property var connections: []
    readonly property var active: connections.find(c => c.active) ?? null

    function toggle() {
        const target = active ?? connections[0];
        if (!target)
            return;
        Quickshell.execDetached(["nmcli", "connection", active ? "down" : "up", "id", target.name]);
        refreshSoon.restart();
    }

    Process {
        id: list
        command: ["nmcli", "-t", "-f", "NAME,TYPE,ACTIVE", "connection", "show"]
        stdout: StdioCollector {
            onStreamFinished: {
                // nmcli -t escapes ":" in names as "\:"
                root.connections = text.trim().split("\n").filter(l => l).map(l => {
                    const f = l.replace(/\\:/g, "\u0001").split(":").map(s => s.replace(/\u0001/g, ":"));
                    return { name: f[0], type: f[1], active: f[2] === "yes" };
                }).filter(c => c.type === "vpn" || c.type === "wireguard");
            }
        }
    }

    Timer {
        interval: 5000
        repeat: true
        running: root.viewers > 0
        triggeredOnStart: true
        onTriggered: list.running = true
    }

    Timer {
        id: refreshSoon
        interval: 1500
        onTriggered: list.running = true
    }
}
