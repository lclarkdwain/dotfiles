// Power menu: five tiles; reboot and shut down need a second press to confirm
import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.services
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

    IpcHandler {
        target: "power"
        function toggle(): void { Panels.toggle("power"); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "power"
        description: "Toggle the power menu"
        onPressed: Panels.toggle("power")
    }

    PanelWindow {
        id: win

        property int sel: 0
        property int armed: -1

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

        visible: root.open
        anchors.top: true
        anchors.bottom: true
        anchors.left: true
        anchors.right: true
        color: Qt.alpha(Theme.crust, 0.9)
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-power"
        WlrLayershell.keyboardFocus: root.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        onVisibleChanged: {
            if (visible) {
                sel = 0;
                armed = -1;
                keys.forceActiveFocus();
            }
        }

        MouseArea {
            anchors.fill: parent
            onClicked: Panels.close()
        }

        Item {
            id: keys
            anchors.fill: parent
            focus: true
            Keys.onEscapePressed: Panels.close()
            Keys.onLeftPressed: win.move(-1)
            Keys.onRightPressed: win.move(1)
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

        Column {
            anchors.centerIn: parent
            spacing: 28

            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 6

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "//  SESSION"
                    color: Theme.accent
                    font.family: Theme.mono
                    font.pixelSize: 11
                    font.letterSpacing: 3
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "POWER"
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 34
                    font.bold: true
                    font.letterSpacing: 4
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
                        readonly property color edge: armed || (cur && modelData.danger) ? Theme.alert : cur ? Theme.accent : Theme.line

                        width: 180
                        height: 220

                        Shape {
                            anchors.fill: parent
                            preferredRendererType: Shape.CurveRenderer

                            ShapePath {
                                fillColor: tile.armed ? Qt.alpha(Theme.alert, 0.2) : tile.cur ? Qt.alpha(Theme.accent, 0.14) : Qt.alpha(Theme.bg, 0.9)
                                strokeColor: tile.edge
                                strokeWidth: 1
                                startX: 0
                                startY: 0
                                PathLine { x: 164; y: 0 }
                                PathLine { x: 180; y: 16 }
                                PathLine { x: 180; y: 220 }
                                PathLine { x: 16; y: 220 }
                                PathLine { x: 0; y: 204 }
                                PathLine { x: 0; y: 0 }
                            }
                        }

                        Rectangle {
                            width: parent.width - 16
                            height: 3
                            color: tile.edge
                        }

                        Text {
                            x: 14
                            y: 14
                            text: "[" + tile.modelData.key + "]"
                            color: tile.cur ? Theme.accent : Theme.dim
                            font.family: Theme.mono
                            font.pixelSize: 12
                        }

                        Text {
                            anchors.centerIn: parent
                            anchors.verticalCenterOffset: -22
                            text: tile.modelData.glyph
                            color: tile.armed ? Theme.alert : tile.cur ? Theme.fg : Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 54
                        }

                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            anchors.bottom: parent.bottom
                            anchors.bottomMargin: 40
                            text: tile.armed ? "CONFIRM?" : tile.modelData.label
                            color: tile.armed ? Theme.alert : Theme.fg
                            font.family: Theme.ui
                            font.pixelSize: 20
                            font.bold: true
                            font.letterSpacing: 3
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
                text: "[← →] SELECT    [ENTER] RUN    [L O S R P] DIRECT    [ESC] CLOSE"
                color: Theme.dim
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 1
            }
        }
    }
}
