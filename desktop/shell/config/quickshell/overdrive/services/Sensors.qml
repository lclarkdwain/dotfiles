pragma Singleton
// Network and disk throughput, load average, uptime and SSD temperature for the desktop HUD; reads only while viewed.
// CPU load and temperature come from SysStats, GPU from Gpu, battery from Battery.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    readonly property bool active: viewers > 0

    // bytes per second across whole disks (nvme0n1, sda), not partitions
    property real readRate: 0
    property real writeRate: 0
    property var lastDisk: null
    // network bytes per second over every interface but loopback
    property real rxRate: 0
    property real txRate: 0
    property var lastNet: null
    // the last 60 readings of each, for the HUD's trace
    property var rxHistory: []
    property var txHistory: []
    // 1, 5 and 15 minute load averages
    property var load: [0, 0, 0]
    // "2d 4h 13m"
    property string uptime: ""
    // hottest NVMe drive, °C; 0 when there is no sensor
    property int ssdTemp: 0
    property var ssdPaths: []

    function bytes(b) {
        return b >= 1048576 ? (b / 1048576).toFixed(1) + " MB/s" : b >= 1024 ? (b / 1024).toFixed(0) + " KB/s" : Math.round(b) + " B/s";
    }

    // fields: major minor name reads merged sectorsRead ... writes merged sectorsWritten; sectors are 512 bytes
    FileView {
        id: diskstats
        path: "/proc/diskstats"
        onLoaded: {
            let rd = 0, wr = 0;
            for (const l of text().split("\n")) {
                const f = l.trim().split(/\s+/);
                if (f.length > 10 && /^(nvme\d+n\d+|sd[a-z]+|vd[a-z]+|mmcblk\d+)$/.test(f[2])) {
                    rd += Number(f[5]) * 512;
                    wr += Number(f[9]) * 512;
                }
            }
            const now = Date.now();
            if (root.lastDisk) {
                const dt = (now - root.lastDisk.t) / 1000;
                root.readRate = Math.max(0, (rd - root.lastDisk.rd) / dt);
                root.writeRate = Math.max(0, (wr - root.lastDisk.wr) / dt);
            }
            root.lastDisk = { rd, wr, t: now };
        }
    }

    // per interface: "wlp9s0: rxBytes packets ... (8 fields) txBytes ..."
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
                root.rxRate = Math.max(0, (rx - root.lastNet.rx) / dt);
                root.txRate = Math.max(0, (tx - root.lastNet.tx) / dt);
                root.rxHistory = root.rxHistory.concat([root.rxRate]).slice(-60);
                root.txHistory = root.txHistory.concat([root.txRate]).slice(-60);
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
        id: loadavg
        path: "/proc/loadavg"
        onLoaded: root.load = text().trim().split(/\s+/).slice(0, 3).map(Number)
    }

    // hwmon numbering changes between boots, so find the nvme sensors by name once
    Process {
        running: true
        command: ["sh", "-c", "for h in /sys/class/hwmon/hwmon*; do [ \"$(cat $h/name)\" = nvme ] && echo $h/temp1_input; done"]
        stdout: StdioCollector {
            onStreamFinished: root.ssdPaths = text.trim().split("\n").filter(p => p !== "")
        }
    }

    Process {
        id: ssd
        command: ["sh", "-c", "cat \"$@\" 2>/dev/null", "sh", ...root.ssdPaths]
        stdout: StdioCollector {
            onStreamFinished: {
                const temps = text.trim().split("\n").map(Number).filter(t => t > 0);
                root.ssdTemp = temps.length ? Math.round(Math.max(...temps) / 1000) : 0;
            }
        }
    }

    Timer {
        interval: 2000
        running: root.active
        repeat: true
        triggeredOnStart: true
        onTriggered: {
            diskstats.reload();
            netdev.reload();
            loadavg.reload();
            uptimeFile.reload();
        }
    }

    Timer {
        interval: 15000
        running: root.active && root.ssdPaths.length > 0
        repeat: true
        triggeredOnStart: true
        onTriggered: ssd.running = true
    }
}
