// The HUD's SYSTEM panel: the main numbers from the system monitor in two columns, and the busiest processes. Samples (through Monitor) only while live.
import QtQuick
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    property bool live: false
    property color sign: Theme.sign.system
    readonly property var m: Monitor

    // keeps Monitor sampling while the HUD is up
    property bool counted: false
    onLiveChanged: {
        if (live === counted)
            return;
        Monitor.viewers += live ? 1 : -1;
        counted = live;
    }
    Component.onCompleted: if (live && !counted) {
        Monitor.viewers += 1;
        counted = true;
    }
    Component.onDestruction: if (counted)
        Monitor.viewers -= 1

    function ghz(mhz) {
        return (mhz / 1000).toFixed(1);
    }

    spacing: Tokens.s4

    // the system monitor's numbers, grouped: { title, rows: [[label, value, warn]] }
    readonly property var cpuRows: [
        ["LOAD", m.cpu + "%", m.cpu > 85],
        ["CLOCK", ghz(m.freqAvg) + " GHZ", false],
        ["PACKAGE", m.cpuTemp + "°C · " + (m.power["package-0"] || 0).toFixed(1) + " W", m.cpuTemp >= (m.limits.cpu_temp || 100) - 10]
    ]
    readonly property var memRows: {
        const mm = m.mem || {};
        return [
            ["USED", m.gib(mm.used || 0) + " / " + m.gib(mm.total || 0) + " GB", mm.total ? mm.used / mm.total > 0.9 : false],
            ["SWAP", mm.swapTotal ? m.gib(mm.swapUsed) + " / " + m.gib(mm.swapTotal) + " GB" : "NONE", false]
        ];
    }
    readonly property var gpuRows: {
        const g = m.gpu || {};
        return m.gpuAsleep || !g.name ? [["STATE", m.gpuAsleep ? "ASLEEP" : "--", false]] : [
            ["LOAD", g.util + "%", g.util > 90],
            ["TEMP", g.temp + "°C · " + Math.round(g.watts) + " W", g.temp > 85],
            ["VRAM", (g.memUsed / 1024).toFixed(1) + " / " + (g.memTotal / 1024).toFixed(1) + " GB", false]
        ];
    }
    readonly property var powerRows: {
        const b = m.bat || {};
        return [
            ["BATTERY", b.capacity ? b.capacity + "% · " + (b.status || "").toUpperCase() : "AC", b.capacity > 0 && b.capacity <= 15],
            ["PROFILE", (m.profile || "--").toUpperCase(), false]
        ];
    }
    Row {
        id: cols
        readonly property real colW: (root.width - spacing) / 2
        spacing: Tokens.px(28)

        Column {
            width: cols.colW
            spacing: Tokens.s4
            HudGroup { sign: root.sign; width: parent.width; title: "CPU"; rows: root.cpuRows }
            HudGroup { sign: root.sign; width: parent.width; title: "MEMORY"; rows: root.memRows }
        }
        Column {
            width: cols.colW
            spacing: Tokens.s4
            HudGroup { sign: root.sign; width: parent.width; title: "GPU"; rows: root.gpuRows }
            HudGroup { sign: root.sign; width: parent.width; title: "POWER"; rows: root.powerRows }
        }
    }

    Row {
        spacing: Tokens.px(28)

        // storage: each mount's fill
        Column {
            width: cols.colW
            spacing: Tokens.s1

            Txt { role: "caption"; text: "STORAGE"; color: Theme.glitch; bottomPadding: Tokens.s1 }
            Repeater {
                model: (root.m.storage || []).slice(0, 2)
                Item {
                    id: mount
                    required property var modelData
                    width: parent.width
                    height: Tokens.px(17)
                    Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: mount.modelData.mount.toUpperCase(); color: Qt.alpha(root.sign, 0.7) }
                    Txt {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        role: "label"
                        text: mount.modelData.used + " / " + mount.modelData.size + " · " + mount.modelData.pct + "%"
                        color: mount.modelData.pct > 90 ? Theme.warn : Theme.bright
                    }
                }
            }
        }

        HudGroup {
            sign: root.sign
            width: cols.colW
            title: "TOP PROCESSES · CPU"
            rows: top.rows.slice(0, 3).map(r => [r.name.toUpperCase(), r.cpu.toFixed(1) + "%", r.cpu > 90])
        }
    }

    // top's second sample, as the monitor uses: ps would give the average since each process started
    Process {
        id: top
        property var rows: []
        command: ["sh", "-c", "top -b -n 2 -d 1 -w 200 | awk '/^top -/{n++} n==2 && $1 ~ /^[0-9]+$/ {print $9 \"\\t\" $12}' | head -n 5"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: top.rows = text.trim().split("\n").filter(l => l).map(l => {
                const [cpu, name] = l.split("\t");
                return { cpu: parseFloat(cpu) || 0, name: name || "" };
            })
        }
    }
    Timer {
        interval: 4000
        running: root.live
        repeat: true
        triggeredOnStart: true
        onTriggered: if (!top.running)
            top.running = true
    }
}
