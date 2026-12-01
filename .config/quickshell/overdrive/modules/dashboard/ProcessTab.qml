// Dashboard processes tab: the busiest processes right now (top's second sample), by CPU or memory. Click a
// row to pin it above the list, where it stops moving; only the pinned row has the two-press END.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    property string sort: "CPU"
    // { pid, user, cpu, mem, name, mine }
    property var rows: []
    // the pinned process: its pid, and its latest sample (kept, marked gone, once it exits)
    property int picked: -1
    property var pinned: null
    property bool armed: false
    onArmedChanged: if (armed) Sounds.play("armed")
    readonly property string me: Quickshell.env("USER") || ""
    // the session itself: ending any of these logs you out or breaks the desktop, so they get no END
    readonly property var essential: /^(Hyprland|Xwayland|qs|quickshell|\.quickshell.*|systemd.*|dbus-.*|pipewire.*|wireplumber|xdg-desktop-portal.*|hypridle|hyprlock|sddm.*|gnome-keyring.*|polkit.*|hyprpolkitagent)$/
    // column positions, shared by the labels and the rows
    readonly property var cols: ({ pid: 10, name: 88, user: 360, cpu: 470, mem: 670, end: width - 104 })

    function parse(text) {
        const parts = text.split("\u001e");
        const users = {};
        for (const line of (parts[1] || "").split("\n")) {
            const f = line.trim().split(/\s+/);
            if (f.length >= 2)
                users[f[0]] = f[1];
        }
        // leave out the sampler's own top, and kernel threads, which have no memory of their own (VIRT 0)
        const all = (parts[0] || "").split("\n").map(l => l.trim().split(/\s+/)).filter(f => f.length >= 12 && /^\d+$/.test(f[0]) && f[11] !== "top" && f[4] !== "0").map(f => {
            const user = users[f[0]] || f[1];
            const name = f.slice(11).join(" ");
            return {
                pid: Number(f[0]),
                user: user,
                cpu: parseFloat(f[8].replace(",", ".")) || 0,
                mem: parseFloat(f[9].replace(",", ".")) || 0,
                name: name,
                mine: user === root.me && !root.essential.test(name),
                gone: false
            };
        });
        if (picked > 0) {
            const now = all.find(r => r.pid === picked);
            pinned = now || (pinned ? Object.assign({}, pinned, { cpu: 0, mem: 0, gone: true }) : null);
        }
        rows = all.filter(r => r.pid !== picked).slice(0, picked > 0 ? 17 : 18);
    }

    function pick(row) {
        armed = false;
        if (picked === row.pid) {
            picked = -1;
            pinned = null;
        } else {
            picked = row.pid;
            pinned = row;
        }
        rows = rows.filter(r => r.pid !== picked);
    }

    function refresh() {
        if (!sample.running)
            sample.running = true;
    }

    function end() {
        if (!pinned || pinned.gone || !pinned.mine)
            return;
        if (!armed) {
            armed = true;
            return;
        }
        Quickshell.execDetached(["kill", "-TERM", String(pinned.pid)]);
        armed = false;
        refresh();
    }

    onSortChanged: refresh()

    // top's first sample covers time since boot; the second covers the last half second
    Process {
        id: sample
        command: ["sh", "-c", "top -b -n 2 -d 0.5 -o %" + (root.sort === "CPU" ? "CPU" : "MEM") + " -w 512 | awk '/^ *PID/{n++} n==2' | sed -n '2,$p'; printf '\\036'; ps -eo pid=,user:32="]
        stdout: StdioCollector {
            onStreamFinished: root.parse(text)
        }
    }

    // the tab only exists while it is shown, so this polls only then
    Timer {
        interval: 1500
        running: true
        repeat: true
        triggeredOnStart: true
        onTriggered: root.refresh()
    }

    // one process: pid, name, user, a CPU and a memory meter; the pinned one is outlined and lit
    component ProcRow: Item {
        id: row

        required property var proc
        property bool pinnedRow: false

        width: root.width
        height: 24

        Rectangle {
            visible: row.pinnedRow
            anchors.fill: parent
            color: Theme.surface
            border.color: row.proc.gone ? Theme.line : Theme.accent
        }

        Text {
            x: root.cols.pid
            anchors.verticalCenter: parent.verticalCenter
            text: row.proc.pid
            color: Theme.muted
            font.family: Theme.mono
            font.pixelSize: 12
        }

        Neon {
            x: root.cols.name
            width: root.cols.user - root.cols.name - 12
            height: parent.height
            lit: row.pinnedRow && !row.proc.gone
            color: Theme.accent
            dimmed: 1

            Text {
                width: parent.width
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: row.proc.name
                color: root.armed && row.pinnedRow ? Theme.alert : row.pinnedRow ? Theme.bright : Theme.fg
                font.family: Theme.ui
                font.pixelSize: 15
                font.bold: true
            }
        }

        Text {
            x: root.cols.user
            width: root.cols.cpu - root.cols.user - 12
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            text: row.proc.user
            color: row.proc.mine ? Theme.fg : Theme.muted
            font.family: Theme.mono
            font.pixelSize: 12
        }

        Row {
            x: root.cols.cpu
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8

            Seg {
                count: 14
                value: row.proc.cpu
                on: Theme.sign.system
                hot: row.proc.cpu > 85
                anchors.verticalCenter: parent.verticalCenter
            }

            Text {
                text: row.proc.gone ? "EXITED" : row.proc.cpu.toFixed(1)
                color: row.proc.gone ? Theme.muted : Theme.sign.system
                font.family: Theme.mono
                font.pixelSize: 12
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Row {
            x: root.cols.mem
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8

            Seg {
                count: 14
                value: row.proc.mem * 4
                on: Theme.sign.memory
                anchors.verticalCenter: parent.verticalCenter
            }

            Text {
                text: row.proc.mem.toFixed(1)
                color: Theme.sign.memory
                font.family: Theme.mono
                font.pixelSize: 12
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: root.pick(row.proc)
        }
    }

    Row {
        id: head
        width: parent.width
        spacing: 16

        Heading {
            topPadding: 0
            anchors.verticalCenter: parent.verticalCenter
            text: "BUSIEST BY " + (root.sort === "CPU" ? "CPU" : "MEMORY")
        }

        Tabs {
            anchors.verticalCenter: parent.verticalCenter
            labels: ["CPU", "MEMORY"]
            current: root.sort === "CPU" ? 0 : 1
            onPicked: i => root.sort = i === 0 ? "CPU" : "MEM"
        }

        Note {
            anchors.verticalCenter: parent.verticalCenter
            text: root.pinned ? "CLICK THE PINNED ROW TO LET IT GO" : "CLICK A ROW TO PIN IT"
        }
    }

    Item {
        id: labels
        anchors.top: head.bottom
        anchors.topMargin: 14
        width: parent.width
        height: 16

        Repeater {
            model: [["PID", root.cols.pid], ["NAME", root.cols.name], ["USER", root.cols.user], ["CPU", root.cols.cpu], ["MEMORY", root.cols.mem]]

            Text {
                required property var modelData
                x: modelData[1]
                text: modelData[0]
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 11
                font.letterSpacing: 1
            }
        }
    }

    // the pinned process, out of the sorting and with the only END
    Item {
        id: pinBox
        anchors.top: labels.bottom
        anchors.topMargin: 6
        width: parent.width
        height: root.pinned ? 34 : 0
        visible: root.pinned !== null

        ProcRow {
            proc: root.pinned || ({ pid: 0, name: "", user: "", cpu: 0, mem: 0, mine: false, gone: true })
            pinnedRow: true
            width: root.cols.end - 12
        }

        Button {
            visible: root.pinned !== null && root.pinned.mine && !root.pinned.gone
            x: root.cols.end
            width: 96
            height: 24
            text: root.armed ? "CONFIRM?" : "END"
            danger: root.armed
            onClicked: root.end()
        }
    }

    Column {
        anchors.top: pinBox.bottom
        anchors.topMargin: root.pinned ? 4 : 6
        width: parent.width
        spacing: 2

        Repeater {
            model: root.rows

            ProcRow {
                required property var modelData
                proc: modelData
            }
        }
    }
}
