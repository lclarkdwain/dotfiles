// Window switcher: cards for every window; Tab or arrows move, Enter or 1-9 focuses
import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    readonly property bool open: Panels.open === "switcher"
    // focused windows, most recent first; updated as focus moves, closed windows dropped
    property var recent: []
    // most recently used first, then windows never focused since the shell started, in creation order
    readonly property var windows: {
        const all = ToplevelManager.toplevels.values;
        return [...recent.filter(t => all.includes(t)), ...all.filter(t => !recent.includes(t))];
    }

    function noteActive() {
        const t = ToplevelManager.activeToplevel;
        if (!t)
            return;
        const all = ToplevelManager.toplevels.values;
        recent = [t, ...recent.filter(x => x !== t && all.includes(x))];
    }

    Component.onCompleted: noteActive()

    Connections {
        target: ToplevelManager
        function onActiveToplevelChanged() {
            root.noteActive();
        }
    }

    function workspaceOf(t) {
        const w = Hyprland.workspaces.values.find(w => w.toplevels.values.some(x => x.wayland === t));
        return w ? w.id : "–";
    }

    IpcHandler {
        target: "switcher"
        function toggle(): void { Panels.toggle("switcher"); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "switcher"
        description: "Toggle the window switcher"
        onPressed: Panels.toggle("switcher")
    }

    PanelWindow {
        id: win

        property int sel: 0

        function go(i) {
            const t = root.windows[i];
            Panels.close();
            if (t)
                t.activate();
        }

        function move(d) {
            const n = root.windows.length;
            if (n)
                sel = (sel + d + n) % n;
        }

        visible: root.open
        anchors.top: true
        anchors.bottom: true
        anchors.left: true
        anchors.right: true
        color: Qt.alpha(Theme.crust, 0.8)
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-switcher"
        WlrLayershell.keyboardFocus: root.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        onVisibleChanged: {
            if (visible) {
                // start on the previous window, like alt-tab
                sel = Math.min(1, Math.max(0, root.windows.length - 1));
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
            Keys.onTabPressed: e => win.move(e.modifiers & Qt.ShiftModifier ? -1 : 1)
            Keys.onBacktabPressed: win.move(-1)
            Keys.onRightPressed: win.move(1)
            Keys.onLeftPressed: win.move(-1)
            Keys.onReturnPressed: win.go(win.sel)
            Keys.onEnterPressed: win.go(win.sel)
            Keys.onPressed: e => {
                if (e.key >= Qt.Key_1 && e.key <= Qt.Key_9 && e.key - Qt.Key_1 < root.windows.length) {
                    win.go(e.key - Qt.Key_1);
                    e.accepted = true;
                }
            }
        }

        Column {
            anchors.centerIn: parent
            spacing: 22

            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 4

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "//  " + root.windows.length + " OPEN"
                    color: Theme.accent
                    font.family: Theme.mono
                    font.pixelSize: 11
                    font.letterSpacing: 3
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "WINDOWS"
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 30
                    font.bold: true
                    font.letterSpacing: 4
                }
            }

            Flow {
                anchors.horizontalCenter: parent.horizontalCenter
                width: Math.max(1, Math.min(root.windows.length, 4)) * 236 - 12
                spacing: 12

                Repeater {
                    model: root.windows

                    Item {
                        id: card

                        required property var modelData
                        required property int index
                        readonly property bool cur: index === win.sel

                        width: 224
                        height: 150

                        Shape {
                            anchors.fill: parent
                            preferredRendererType: Shape.CurveRenderer

                            ShapePath {
                                fillColor: card.cur ? Qt.alpha(Theme.accent, 0.14) : Qt.alpha(Theme.bg, 0.9)
                                strokeColor: card.cur ? Theme.accent : Theme.line
                                strokeWidth: 1
                                startX: 0
                                startY: 0
                                PathLine { x: 208; y: 0 }
                                PathLine { x: 224; y: 16 }
                                PathLine { x: 224; y: 150 }
                                PathLine { x: 16; y: 150 }
                                PathLine { x: 0; y: 134 }
                                PathLine { x: 0; y: 0 }
                            }
                        }

                        Rectangle {
                            visible: card.cur
                            width: parent.width - 16
                            height: 3
                            color: Theme.accent
                        }

                        Rectangle {
                            x: 12
                            y: 14
                            width: 24
                            height: 20
                            color: "transparent"
                            border.color: card.cur ? Theme.accent : Theme.dim

                            Text {
                                anchors.centerIn: parent
                                text: card.index + 1
                                color: card.cur ? Theme.fg : Theme.dim
                                font.family: Theme.mono
                                font.pixelSize: 11
                            }
                        }

                        Text {
                            anchors.right: parent.right
                            anchors.rightMargin: 24
                            anchors.top: parent.top
                            anchors.topMargin: 16
                            text: "WS " + root.workspaceOf(card.modelData)
                            color: Theme.dim
                            font.family: Theme.mono
                            font.pixelSize: 10
                        }

                        AppIcon {
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: 42
                            size: 48
                            appId: card.modelData.appId
                        }

                        Text {
                            x: 14
                            y: 104
                            width: parent.width - 28
                            elide: Text.ElideRight
                            horizontalAlignment: Text.AlignHCenter
                            text: card.modelData.title || card.modelData.appId
                            color: card.cur ? Theme.bright : Theme.fg
                            font.family: Theme.text
                            font.pixelSize: 12
                            font.weight: Font.DemiBold
                        }

                        Text {
                            x: 14
                            y: 124
                            width: parent.width - 28
                            elide: Text.ElideRight
                            horizontalAlignment: Text.AlignHCenter
                            text: (card.modelData.appId || "").toUpperCase()
                            color: Theme.dim
                            font.family: Theme.ui
                            font.pixelSize: 10
                            font.letterSpacing: 2
                        }

                        MouseArea {
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onEntered: win.sel = card.index
                            onClicked: win.go(card.index)
                        }
                    }
                }
            }

            Note {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "[TAB / ← →] SELECT    [ENTER] FOCUS    [1-9] DIRECT    [ESC] CLOSE"
            }
        }
    }
}
