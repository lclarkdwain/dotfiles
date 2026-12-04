pragma Singleton
// CPU, memory and swap use, CPU history and package temperature, read from /proc and hwmon every 2.5s
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int cpu: 0
    property int mem: 0
    property real memUsedGb: 0
    property real memTotalGb: 0
    property int swap: 0
    property real swapUsedGb: 0
    property real swapTotalGb: 0
    property int cpuTemp: 0
    // last 60 CPU samples, 0..100
    property var cpuHistory: []
    property var memHistory: []
    property var last: null

    FileView {
        id: stat
        path: "/proc/stat"
        onLoaded: {
            const f = text().split("\n")[0].trim().split(/\s+/).slice(1).map(Number);
            const idle = f[3] + f[4];
            const total = f.reduce((a, b) => a + b, 0);
            if (root.last) {
                const dt = total - root.last.total;
                root.cpu = dt > 0 ? Math.round(100 * (1 - (idle - root.last.idle) / dt)) : 0;
                root.cpuHistory = root.cpuHistory.concat([root.cpu]).slice(-60);
            }
            root.last = { idle, total };
        }
    }

    FileView {
        id: meminfo
        path: "/proc/meminfo"
        onLoaded: {
            const t = text();
            const kb = k => Number((t.match(new RegExp("^" + k + ":\\s+(\\d+)", "m")) || [0, 0])[1]);
            const total = kb("MemTotal");
            const used = total - kb("MemAvailable");
            root.mem = total > 0 ? Math.round(100 * used / total) : 0;
            root.memUsedGb = used / 1048576;
            root.memTotalGb = total / 1048576;
            const swapTotal = kb("SwapTotal");
            const swapUsed = swapTotal - kb("SwapFree");
            root.swap = swapTotal > 0 ? Math.round(100 * swapUsed / swapTotal) : 0;
            root.swapUsedGb = swapUsed / 1048576;
            root.swapTotalGb = swapTotal / 1048576;
            root.memHistory = root.memHistory.concat([root.mem]).slice(-60);
        }
    }

    // the CPU package sensor: coretemp (Intel) or k10temp/zenpower (AMD); hwmon numbers change between boots
    Process {
        running: true
        command: ["sh", "-c", "for d in /sys/class/hwmon/hwmon*; do case $(cat $d/name) in coretemp|k10temp|zenpower) echo $d/temp1_input; exit;; esac; done"]
        stdout: StdioCollector {
            onStreamFinished: temp.path = text.trim()
        }
    }

    FileView {
        id: temp
        onLoaded: root.cpuTemp = Math.round(parseInt(text()) / 1000)
    }

    Timer {
        interval: 2500
        running: true
        repeat: true
        onTriggered: {
            stat.reload();
            meminfo.reload();
            if (temp.path)
                temp.reload();
        }
    }
}
