// Dashboard processes tab: the busiest processes right now (top's second sample), by CPU or memory,
// with a two-press END that asks one of your own processes to quit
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
    property int armed: -1
    readonly property string me: Quickshell.env("USER") || ""
    // the session itself: ending any of these logs you out or breaks the desktop, so they get no END
    readonly property var essential: /^(Hyprland|Xwayland|qs|quickshell|\.quickshell.*|systemd.*|dbus-.*|pipewire.*|wireplumber|xdg-desktop-portal.*|hypridle|hyprlock|sddm.*|gnome-keyring.*|polkit.*|hyprpolkitagent)$/

    function parse(text) {
        const parts = text.split("\u001e");
        const users = {};
        for (const line of (parts[1] || "").split("\n")) {
            const f = line.trim().split(/\s+/);
            if (f.length >= 2)
                users[f[0]] = f[1];
        }
        // the sampler's own top shows up in its output; leave it out
        rows = (parts[0] || "").split("\n").map(l => l.trim().split(/\s+/)).filter(f => f.length >= 12 && /^\d+$/.test(f[0]) && f[11] !== "top").map(f => {
            const user = users[f[0]] || f[1];
            return {
                pid: Number(f[0]),
                user: user,
                cpu: parseFloat(f[8].replace(",", ".")) || 0,
                mem: parseFloat(f[9].replace(",", ".")) || 0,
                name: f.slice(11).join(" "),
                mine: user === root.me && !root.essential.test(f.slice(11).join(" "))
            };
        });
    }

    function refresh() {
        if (!sample.running)
            sample.running = true;
    }

    function end(row) {
        if (armed !== row.pid) {
            armed = row.pid;
            return;
        }
        Quickshell.execDetached(["kill", "-TERM", String(row.pid)]);
        armed = -1;
        refresh();
    }

    onSortChanged: refresh()

    // top's first sample covers time since boot; the second covers the last half second
    Process {
        id: sample
        command: ["sh", "-c", "top -b -n 2 -d 0.5 -o %" + (root.sort === "CPU" ? "CPU" : "MEM") + " -w 512 | awk '/^ *PID/{n++} n==2' | sed -n '2,19p'; printf '\\036'; ps -eo pid=,user:32="]
        stdout: StdioCollector {
            onStreamFinished: root.parse(text)
        }
    }

    // the tab only exists while it is shown, so this polls only then
    Timer {
        interval: 2500
        running: true
        repeat: true
        triggeredOnStart: true
        onTriggered: root.refresh()
    }

    Row {
        id: head
        width: parent.width
        spacing: 16

        Heading {
            topPadding: 0
            anchors.verticalCenter: parent.verticalCenter
            text: "BUSIEST " + root.rows.length + " BY " + (root.sort === "CPU" ? "CPU" : "MEMORY")
        }

        Tabs {
            anchors.verticalCenter: parent.verticalCenter
            labels: ["CPU", "MEMORY"]
            current: root.sort === "CPU" ? 0 : 1
            onPicked: i => root.sort = i === 0 ? "CPU" : "MEM"
        }
    }

    // column positions, shared by the header and the rows
    readonly property var cols: ({ pid: 0, name: 80, user: 360, cpu: 470, mem: 670, end: width - 96 })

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

    Column {
        anchors.top: labels.bottom
        anchors.topMargin: 6
        width: parent.width
        spacing: 2

        Repeater {
            model: root.rows

            Item {
                id: row

                required property var modelData
                readonly property bool armed: root.armed === modelData.pid

                width: parent.width
                height: 22

                Text {
                    x: root.cols.pid
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.modelData.pid
                    color: Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: 12
                }

                Text {
                    x: root.cols.name
                    width: root.cols.user - root.cols.name - 12
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: row.modelData.name
                    color: row.armed ? Theme.alert : Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 15
                    font.bold: true
                }

                Text {
                    x: root.cols.user
                    width: root.cols.cpu - root.cols.user - 12
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: row.modelData.user
                    color: row.modelData.mine ? Theme.fg : Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: 12
                }

                Row {
                    x: root.cols.cpu
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8

                    Seg {
                        count: 14
                        value: row.modelData.cpu
                        on: Theme.sign.system
                        hot: row.modelData.cpu > 85
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Text {
                        text: row.modelData.cpu.toFixed(1)
                        color: Theme.sign.system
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
                        value: row.modelData.mem * 4
                        on: Theme.sign.memory
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Text {
                        text: row.modelData.mem.toFixed(1)
                        color: Theme.sign.memory
                        font.family: Theme.mono
                        font.pixelSize: 12
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }

                Button {
                    visible: row.modelData.mine
                    x: root.cols.end
                    width: 88
                    height: 20
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.armed ? "CONFIRM?" : "END"
                    danger: row.armed
                    onClicked: root.end(row.modelData)
                }
            }
        }
    }
}
