// Window switcher: cards for every window; Tab or arrows move, Enter or 1-9 focuses
import QtQuick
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
        // special workspaces have negative ids; show their name instead
        return !w ? "–" : w.id < 0 ? w.name.replace("special:", "").toUpperCase() : w.id;
    }

    ShellAction {
        name: "switcher"
        description: "Toggle the window switcher"
        onTriggered: Panels.toggle("switcher")
    }

    PanelOverlay {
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

        name: "switcher"
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.8)

        onVisibleChanged: {
            if (visible) {
                // start on the previous window, like alt-tab
                sel = Math.min(1, Math.max(0, root.windows.length - 1));
                keys.forceActiveFocus();
            }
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
                    text: "// " + root.windows.length + " OPEN"
                    color: Theme.glitch
                    font.family: Theme.mono
                    font.pixelSize: 12
                    font.letterSpacing: 1.5
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "WINDOWS"
                    color: Theme.head
                    font.family: Theme.text
                    font.pixelSize: 32
                    font.bold: true
                    font.letterSpacing: 3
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

                        Chamfer {
                            anchors.fill: parent
                            topRight: 14
                            bottomLeft: 14
                            fill: card.cur ? Theme.surface : Qt.alpha(Theme.bg, 0.9)
                            stroke: card.cur ? Theme.accent : Theme.line
                        }

                        Rectangle {
                            x: 12
                            y: 14
                            width: 24
                            height: 24
                            color: card.cur ? Theme.accent : "transparent"
                            border.color: card.cur ? Theme.accent : Theme.line

                            Text {
                                anchors.centerIn: parent
                                text: card.index < 9 ? card.index + 1 : ""
                                color: card.cur ? Theme.bg : Theme.accent
                                font.family: Theme.mono
                                font.pixelSize: 13
                            }
                        }

                        Text {
                            anchors.right: parent.right
                            anchors.rightMargin: 24
                            anchors.top: parent.top
                            anchors.topMargin: 16
                            text: "WS " + root.workspaceOf(card.modelData)
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 12
                        }

                        Neon {
                            anchors.fill: parent
                            lit: card.cur
                            color: Theme.accent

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
                                font.family: Theme.ui
                                font.pixelSize: 15
                                font.bold: true
                            }

                            Text {
                                x: 14
                                y: 124
                                width: parent.width - 28
                                elide: Text.ElideRight
                                horizontalAlignment: Text.AlignHCenter
                                text: (card.modelData.appId || "").toUpperCase()
                                color: Theme.muted
                                font.family: Theme.mono
                                font.pixelSize: 11
                                font.letterSpacing: 1
                            }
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

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "[TAB / ← →] PICK   [ENTER] FOCUS   [1-9] DIRECT   [ESC] CLOSE"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }
        }
    }
}
