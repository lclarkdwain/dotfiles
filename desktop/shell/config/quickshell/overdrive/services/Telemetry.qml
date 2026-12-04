pragma Singleton
// Live system feeds for the dashboard: network rates, disk usage, uptime; collects only while it is open
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // set by each dashboard window while it is open
    property int viewers: 0
    readonly property bool active: viewers > 0

    property var storage: []
    property int disk: 0
    // root filesystem's used and total size as df prints them, e.g. "205G"
    property string diskUsed: ""
    property string diskSize: ""
    property string uptime: ""
    property string kernel: ""
    property string host: ""
    property string user: Quickshell.env("USER") || ""
    property var lastNet: null
    // bytes per second, plus the last 60 samples of each
    property real rxRate: 0
    property real txRate: 0
    property var rxHistory: []
    property var txHistory: []

    function push(list, line, max) {
        const out = list.concat([line]);
        return out.length > max ? out.slice(out.length - max) : out;
    }

    Process {
        id: df
        command: ["df", "-h", "--output=source,target,used,size,pcent", "-x", "tmpfs", "-x", "devtmpfs", "-x", "efivarfs", "-x", "overlay"]
        stdout: StdioCollector {
            onStreamFinished: {
                // one row per device: Btrfs subvolumes share a source, keep its shortest mount point
                const all = text.trim().split("\n").slice(1).map(l => l.trim().split(/\s+/));
                const bySource = {};
                for (const r of all)
                    if (!bySource[r[0]] || r[1].length < bySource[r[0]][1].length)
                        bySource[r[0]] = r;
                const rows = Object.values(bySource).sort((a, b) => a[1].localeCompare(b[1])).map(r => r.slice(1));
                root.storage = rows.slice(0, 7).map(r => (r[0].length > 18 ? "…" + r[0].slice(-17) : r[0]).padEnd(19) + r[1].padStart(6) + " / " + r[2].padEnd(6) + r[3].padStart(5));
                const rootfs = rows.find(r => r[0] === "/");
                root.disk = rootfs ? parseInt(rootfs[3]) : 0;
                root.diskUsed = rootfs ? rootfs[1] : "";
                root.diskSize = rootfs ? rootfs[2] : "";
            }
        }
    }

    FileView {
        id: netdev
        path: "/proc/net/dev"
        onLoaded: {
            let rx = 0, tx = 0;
            for (const l of text().split("\n").slice(2)) {
                const [name, rest] = l.split(":");
                if (!rest || name.trim() === "lo")
                    continue;
                const f = rest.trim().split(/\s+/).map(Number);
                rx += f[0];
                tx += f[8];
            }
            const now = Date.now();
            if (root.lastNet) {
                const dt = (now - root.lastNet.t) / 1000;
                // an interface that goes away lowers the sum; that is not negative traffic
                root.rxRate = Math.max(0, (rx - root.lastNet.rx) / dt);
                root.txRate = Math.max(0, (tx - root.lastNet.tx) / dt);
                root.rxHistory = root.push(root.rxHistory, root.rxRate, 60);
                root.txHistory = root.push(root.txHistory, root.txRate, 60);
            }
            root.lastNet = { rx, tx, t: now };
        }
    }

    FileView {
        id: uptimeFile
        path: "/proc/uptime"
        onLoaded: {
            const s = Math.floor(parseFloat(text()));
            root.uptime = Math.floor(s / 86400) + "d " + Math.floor(s % 86400 / 3600) + "h " + Math.floor(s % 3600 / 60) + "m";
        }
    }

    FileView {
        path: "/proc/sys/kernel/osrelease"
        onLoaded: root.kernel = text().trim()
    }

    FileView {
        path: "/proc/sys/kernel/hostname"
        onLoaded: root.host = text().trim()
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.active
        triggeredOnStart: true
        onTriggered: netdev.reload()
    }

    // uptime is shown in minutes, disk usage changes slowly
    Timer {
        interval: 30000
        repeat: true
        running: root.active
        triggeredOnStart: true
        onTriggered: {
            df.running = true;
            uptimeFile.reload();
        }
    }
}
