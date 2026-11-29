pragma Singleton
// NVIDIA GPU load, temperature and memory while something shows them. Never wakes a sleeping GPU:
// it checks the PCI runtime power state first, because nvidia-smi would bring the card out of D3.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    property string name: ""
    property string device: ""
    property bool sleeping: false
    property int load: 0
    property int temp: 0
    property int memUsed: 0
    property int memTotal: 0
    property var history: []
    readonly property bool present: device !== ""

    Process {
        id: find
        running: true
        command: ["sh", "-c", "ls -d /sys/bus/pci/drivers/nvidia/0000:* 2>/dev/null | head -n1"]
        stdout: StdioCollector {
            onStreamFinished: root.device = text.trim()
        }
    }

    FileView {
        id: power
        path: root.device ? root.device + "/power/runtime_status" : ""
        onLoaded: {
            root.sleeping = text().trim() === "suspended";
            if (!root.sleeping)
                smi.running = true;
        }
    }

    Process {
        id: smi
        command: ["nvidia-smi", "--query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total,name", "--format=csv,noheader,nounits"]
        stdout: StdioCollector {
            onStreamFinished: {
                const p = text.trim().split(",").map(s => s.trim());
                if (p.length < 5)
                    return;
                root.load = +p[0];
                root.temp = +p[1];
                root.memUsed = +p[2];
                root.memTotal = +p[3];
                root.name = p[4].replace(/^NVIDIA\s+/, "");
            }
        }
    }

    Timer {
        interval: 2500
        repeat: true
        running: root.viewers > 0 && root.present
        triggeredOnStart: true
        onTriggered: {
            power.reload();
            const h = root.history.concat([root.sleeping ? 0 : root.load]);
            root.history = h.slice(-60);
        }
    }
}
