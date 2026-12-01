// Power menu: five tiles; reboot and shut down need a second press to confirm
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
        { key: "O", label: "LOG OUT", glyph: "󰍃", cmd: Session.logout, danger: false },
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

        name: "power"
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.9)

        onVisibleChanged: {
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

        Column {
            id: menu

            readonly property string up: {
                const secs = Math.floor(parseFloat(uptime.text() || "0"));
                const h = Math.floor(secs / 3600), m = Math.floor(secs % 3600 / 60);
                return (h > 0 ? h + "H" : "") + String(m).padStart(h > 0 ? 2 : 1, "0") + "M";
            }

            anchors.centerIn: parent
            spacing: 26

            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 4

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "// SESSION : UP " + menu.up
                    color: Theme.glitch
                    font.family: Theme.mono
                    font.pixelSize: 12
                    font.letterSpacing: 1.5
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "POWER"
                    color: Theme.head
                    font.family: Theme.text
                    font.pixelSize: 34
                    font.bold: true
                    font.letterSpacing: 3
                }
            }

            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 16

                Repeater {
                    model: root.items

                    Item {
                        id: tile

                        required property var modelData
                        required property int index
                        readonly property bool cur: index === win.sel
                        readonly property bool armed: index === win.armed
                        // the sign's colour: coral for reboot and shut down, cyan otherwise, red once armed
                        readonly property color sign: armed ? Theme.alert : modelData.danger ? Theme.glitch : Theme.accent

                        width: 180
                        height: 220

                        Chamfer {
                            anchors.fill: parent
                            topRight: 16
                            bottomLeft: 16
                            fill: tile.cur ? Theme.surface : Qt.alpha(Theme.bg, 0.9)
                            stroke: tile.armed ? Theme.alert : tile.cur ? tile.sign : Theme.line
                        }

                        // hazard band across the foot of an armed tile
                        Hatch {
                            visible: tile.armed
                            x: 18
                            y: parent.height - 22
                            width: parent.width - 36
                            height: 8
                            gap: 6
                            lineWidth: 2
                            stripe: Theme.alert
                        }

                        Rectangle {
                            x: 14
                            y: 14
                            width: 26
                            height: 26
                            color: tile.armed ? Theme.alert : tile.cur ? tile.sign : "transparent"
                            border.color: tile.armed ? Theme.alert : tile.cur ? tile.sign : Theme.line

                            Text {
                                anchors.centerIn: parent
                                text: tile.modelData.key
                                color: tile.cur || tile.armed ? Theme.bg : Theme.accent
                                font.family: Theme.mono
                                font.pixelSize: 14
                            }
                        }

                        Neon {
                            anchors.fill: parent
                            lit: tile.cur && !tile.armed
                            buzz: tile.armed
                            color: tile.sign

                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: 66
                                text: tile.modelData.glyph
                                color: tile.armed ? Theme.alert : tile.modelData.danger ? Theme.glitch : tile.cur ? Theme.bright : Theme.fg
                                font.family: Theme.mono
                                font.pixelSize: 54
                            }

                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: 150
                                text: tile.armed ? tile.modelData.label + "?" : tile.modelData.label
                                color: tile.armed ? Theme.alert : tile.modelData.danger ? Theme.glitch : tile.cur ? Theme.bright : Theme.fg
                                font.family: Theme.text
                                font.pixelSize: 18
                                font.bold: true
                                font.letterSpacing: 2
                            }

                            Text {
                                visible: tile.armed
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: 176
                                text: "PRESS AGAIN"
                                color: Theme.alert
                                font.family: Theme.mono
                                font.pixelSize: 11
                                font.letterSpacing: 2
                            }
                        }

                        MouseArea {
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onEntered: {
                                win.sel = tile.index;
                                if (win.armed !== tile.index)
                                    win.armed = -1;
                            }
                            onClicked: win.run(tile.index)
                        }
                    }
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "[← →] PICK   [ENTER] RUN   [L O S R P] DIRECT   [ESC] CLOSE"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }
        }
    }
}
