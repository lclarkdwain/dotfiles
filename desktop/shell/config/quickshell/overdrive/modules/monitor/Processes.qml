// The busiest processes right now (top's second sample), by CPU or memory, as many as fit. Click a row to pin
// it above the list, where it stops moving; only the pinned row has the two-press END, and only for your own
// processes outside the session.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

SubPanel {
    id: root

    property string sort: "CPU"
    // { pid, user, cpu, mem, res, state, name, mine, gone }
    property var rows: []
    property int total: 0
    property int picked: -1
    property var pinned: null
    property bool armed: false
    onArmedChanged: if (armed) Sounds.play("armed")
    readonly property string me: Quickshell.env("USER") || ""
    // ending any of these logs you out or breaks the desktop, so they get no END
    readonly property var essential: /^(Hyprland|Xwayland|qs|quickshell|\.quickshell.*|systemd.*|dbus-.*|pipewire.*|wireplumber|xdg-desktop-portal.*|hypridle|hyprlock|sddm.*|gnome-keyring.*|polkit.*|hyprpolkitagent)$/
    readonly property int rowHeight: Tokens.px(22)
    // rows that fit under the column heads and above the footer, each row plus its spacing
    readonly property int fit: Math.max(4, Math.floor((height - Tokens.px(30) - pad - Tokens.px(18) - Tokens.px(26) - (pinned ? rowHeight + Tokens.s1 : 0)) / (rowHeight + Tokens.s1)))
    readonly property var cols: ({ pid: 0, name: Tokens.px(58), cpu: width - 2 * pad - Tokens.px(190), mem: width - 2 * pad - Tokens.px(92), res: width - 2 * pad - Tokens.px(42) })

    title: "PROCESSES"
    sign: Theme.sign.system
    headerRight: Tabs {
        labels: ["CPU", "MEMORY"]
        current: root.sort === "CPU" ? 0 : 1
        onPicked: i => root.sort = i === 0 ? "CPU" : "MEM"
    }

    // "1.2g", "512m", "80000" (KiB) to a short size
    function size(s) {
        const n = parseFloat(s), u = s.slice(-1);
        const kib = u === "g" ? n * 1048576 : u === "m" ? n * 1024 : u === "t" ? n * 1073741824 : n;
        return kib >= 1048576 ? (kib / 1048576).toFixed(1) + "G" : Math.round(kib / 1024) + "M";
    }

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
                res: size(f[5]),
                state: f[7],
                cpu: parseFloat(f[8].replace(",", ".")) || 0,
                mem: parseFloat(f[9].replace(",", ".")) || 0,
                name: name,
                mine: user === me && !essential.test(name),
                gone: false
            };
        });
        total = all.length;
        if (picked > 0) {
            const now = all.find(r => r.pid === picked);
            pinned = now || (pinned ? Object.assign({}, pinned, { cpu: 0, mem: 0, gone: true }) : null);
        }
        rows = all.filter(r => r.pid !== picked).slice(0, 40);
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

    function end() {
        if (!pinned || pinned.gone || !pinned.mine)
            return;
        if (!armed) {
            armed = true;
            return;
        }
        Quickshell.execDetached(["kill", "-TERM", String(pinned.pid)]);
        armed = false;
        if (!sample.running)
            sample.running = true;
    }

    onSortChanged: if (!sample.running) sample.running = true

    // top's first sample covers time since boot; the second covers the last half second
    Process {
        id: sample
        command: ["sh", "-c", "top -b -n 2 -d 0.5 -o %" + root.sort + " -w 512 | awk '/^ *PID/{n++} n==2' | sed -n '2,$p'; printf '\\036'; ps -eo pid=,user:32="]
        stdout: StdioCollector {
            onStreamFinished: root.parse(text)
        }
    }
    // this exists only while the monitor shows, so it polls only then
    Timer {
        interval: 2000
        running: true
        repeat: true
        triggeredOnStart: true
        onTriggered: if (!sample.running) sample.running = true
    }

    component ProcRow: Item {
        id: row
        required property var proc
        property bool pinnedRow: false
        width: parent ? parent.width : 0
        height: root.rowHeight

        Rectangle {
            visible: row.pinnedRow
            anchors.fill: parent
            color: Qt.alpha(root.sign, 0.08)
            border.color: row.proc.gone ? Theme.line : root.sign
        }
        Txt { x: root.cols.pid + Tokens.s2; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: row.proc.pid }
        Txt {
            x: root.cols.name
            width: root.cols.cpu - root.cols.name - Tokens.s4
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            role: "body"
            font.bold: true
            color: root.armed && row.pinnedRow ? Theme.glitch : row.proc.mine ? Theme.bright : Theme.fg
            text: row.proc.name + (row.proc.state === "D" ? "  · IO WAIT" : row.proc.state === "Z" ? "  · ZOMBIE" : "")
        }
        Seg {
            x: root.cols.cpu
            anchors.verticalCenter: parent.verticalCenter
            count: 8
            value: row.proc.cpu
            on: Theme.sign.system
            hot: row.proc.cpu > 85
            hotColor: Theme.glitch
        }
        Txt { x: root.cols.cpu + Tokens.px(52); anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: Theme.sign.system; text: row.proc.gone ? "GONE" : row.proc.cpu.toFixed(0) }
        Txt { x: root.cols.mem; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: Theme.sign.memory; text: row.proc.mem.toFixed(1) }
        Txt { x: root.cols.res; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: row.proc.res }
        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: root.pick(row.proc)
        }
    }

    Column {
        width: parent.width
        spacing: Tokens.s1

        Item {
            width: parent.width
            height: Tokens.px(18)
            Repeater {
                model: [["PID", root.cols.pid], ["NAME", root.cols.name], ["CPU %", root.cols.cpu], ["MEM %", root.cols.mem], ["RES", root.cols.res]]
                Txt { required property var modelData; x: modelData[1]; role: "label"; text: modelData[0] }
            }
        }

        Row {
            visible: root.pinned !== null
            width: parent.width
            spacing: Tokens.s3
            ProcRow {
                width: parent.width - (endButton.visible ? endButton.width + Tokens.s3 : 0)
                proc: root.pinned || ({ pid: 0, name: "", user: "", cpu: 0, mem: 0, res: "", state: "", mine: false, gone: true })
                pinnedRow: true
            }
            Button {
                id: endButton
                visible: root.pinned !== null && root.pinned.mine && !root.pinned.gone
                width: Tokens.px(84)
                height: root.rowHeight
                text: root.armed ? "CONFIRM?" : "END"
                danger: root.armed
                onClicked: root.end()
            }
        }

        Repeater {
            // by slot, so a new sample updates rows in place instead of rebuilding them
            model: Math.min(root.fit, root.rows.length)
            ProcRow {
                required property int index
                proc: root.rows[index] ?? { pid: 0, name: "", user: "", cpu: 0, mem: 0, res: "", state: "", mine: false, gone: false }
            }
        }

        Txt {
            topPadding: Tokens.s3
            role: "caption"
            text: root.total + " PROCESSES · " + (root.pinned ? "CLICK THE PINNED ROW TO LET IT GO" : "CLICK A ROW TO PIN IT")
        }
    }
}
