// Power menu: five cells of a Draft frame; log out, reboot and shut down need a second press to confirm
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.services
import qs.components
import qs.theme

Scope {
    id: root

    readonly property bool open: Panels.open === "power"
    readonly property var items: [
        { key: "L", label: "LOCK", glyph: "\u{f033e}", cmd: Session.lock, danger: false },
        { key: "O", label: "LOG OUT", glyph: "󰍃", cmd: Session.logout, danger: true },
        { key: "S", label: "SUSPEND", glyph: "󰒲", cmd: Session.suspend, danger: false },
        { key: "R", label: "REBOOT", glyph: "\u{f0709}", cmd: Session.reboot, danger: true },
        { key: "P", label: "SHUT DOWN", glyph: "⏻", cmd: Session.poweroff, danger: true }
    ]

    ShellAction {
        name: "power"
        description: "Toggle the power menu"
        onTriggered: Panels.toggle("power")
    }

    PanelOverlay {
        id: win

        property int sel: 0
        property int armed: -1
        onArmedChanged: if (armed >= 0) Sounds.play("armed")

        function run(i) {
            const it = root.items[i];
            if (Session.blocked(it.cmd)) {
                sel = i;
                return;
            }
            if (it.danger && armed !== i) {
                armed = i;
                sel = i;
                return;
            }
            Panels.close();
            Session.run(it.cmd);
        }

        function move(d) {
            sel = (sel + d + root.items.length) % root.items.length;
            armed = -1;
        }

        property var pointer: null // where PickArea last saw it

        name: "power"
        frame: menu
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.9)

        onVisibleChanged: {
            pointer = null;
            if (visible) {
                sel = 0;
                armed = -1;
                keys.forceActiveFocus();
            }
        }

        // session uptime for the header, read each time the menu opens
        FileView {
            id: uptime
            path: "/proc/uptime"
        }

        onWantedChanged: if (wanted) uptime.reload()

        Item {
            id: keys
            anchors.fill: parent
            focus: true
            Keys.onEscapePressed: Panels.close()
            Keys.onLeftPressed: win.move(-1)
            Keys.onRightPressed: win.move(1)
            Keys.onUpPressed: win.move(-1)
            Keys.onDownPressed: win.move(1)
            Keys.onReturnPressed: win.run(win.sel)
            Keys.onEnterPressed: win.run(win.sel)
            Keys.onPressed: e => {
                const i = root.items.findIndex(it => it.key === e.text.toUpperCase());
                if (i >= 0) {
                    win.sel = i;
                    win.run(i);
                    e.accepted = true;
                }
            }
        }

        // swallow clicks inside the menu
        MouseArea {
            anchors.fill: menu
        }

        Draft {
            id: menu

            readonly property string up: {
                const secs = Math.floor(parseFloat(uptime.text() || "0"));
                const h = Math.floor(secs / 3600), m = Math.floor(secs % 3600 / 60);
                return (h > 0 ? h + "H" : "") + String(m).padStart(h > 0 ? 2 : 1, "0") + "M";
            }

            anchors.centerIn: parent
            width: Tokens.px(720)
            height: Tokens.px(170)
            shown: win.wanted
            tvOff: true
            title: "SESSION"
            tag: "UP " + up
            sign: Theme.head
            cells: root.items.length
            selected: win.sel

            Row {
                Repeater {
                    model: root.items

                    Item {
                        id: cell

                        required property var modelData
                        required property int index
                        readonly property bool cur: index === win.sel
                        readonly property bool armed: index === win.armed
                        readonly property bool blocked: Session.blocked(modelData.cmd)
                        readonly property color ink: blocked ? Theme.muted : armed || modelData.danger ? Theme.glitch : cur ? Theme.bright : Theme.fg

                        width: menu.cellWidth
                        height: menu.height - menu.head - 2

                        Txt {
                            x: Tokens.s3
                            y: Tokens.s2
                            role: "caption"
                            text: cell.modelData.key
                            color: cell.cur ? Theme.head : Qt.alpha(Theme.head, 0.6)
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: parent.height * 0.24
                            text: cell.modelData.glyph
                            color: cell.ink
                            font.family: Theme.icon
                            font.pixelSize: Tokens.px(28)
                        }
                        Txt {
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: parent.height * 0.66
                            role: "label"
                            text: cell.blocked ? "UPDATING" : cell.armed ? "PRESS AGAIN" : cell.modelData.label
                            color: cell.ink
                        }

                        PickArea {
                            anchors.fill: parent
                            host: win
                            cursorShape: Qt.PointingHandCursor
                            onPointed: {
                                win.sel = cell.index;
                                if (win.armed !== cell.index)
                                    win.armed = -1;
                            }
                            onClicked: win.run(cell.index)
                        }
                    }
                }
            }
        }

        Txt {
            anchors.horizontalCenter: menu.horizontalCenter
            anchors.top: menu.bottom
            anchors.topMargin: Tokens.s5
            visible: win.wanted
            role: "caption"
            text: Updates.running ? "AN UPDATE IS RUNNING  ·  LOG OUT, REBOOT AND SHUT DOWN WAIT FOR IT  ·  ESC CLOSE" : "← → PICK  ·  ENTER RUN  ·  L O S R P DIRECT  ·  ESC CLOSE"
            color: Qt.alpha(Theme.head, 0.6)
        }
    }
}
