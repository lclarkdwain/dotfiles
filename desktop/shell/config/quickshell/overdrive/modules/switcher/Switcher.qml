// Window switcher: a Draft frame with a cell for every window; Tab or arrows move, Enter or 1-9 focuses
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
        // the window picked, focused once the overlay is gone: while it is up it holds the keyboard, and
        // Hyprland hands focus back to the window it took it from when it goes
        property var picked: null

        function go(i) {
            picked = root.windows[i] || null;
            Panels.close();
        }

        function move(d) {
            const n = root.windows.length;
            if (n)
                sel = (sel + d + n) % n;
        }

        property var pointer: null // where PickArea last saw it

        name: "switcher"
        frame: grid
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.8)

        onVisibleChanged: {
            pointer = null;
            if (!visible && picked) {
                Hypr.focusWindow(picked);
                picked = null;
            }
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

        // swallow clicks inside the grid
        MouseArea {
            anchors.fill: grid
        }

        Draft {
            id: grid

            readonly property int n: Math.max(1, root.windows.length)
            readonly property int across: Math.min(n, 5)
            readonly property real cw: Tokens.px(200)
            readonly property real ch: Tokens.px(150)

            anchors.centerIn: parent
            width: margin + 1 + across * cw
            height: head + 1 + Math.ceil(n / across) * ch
            shown: win.wanted
            tvOff: true
            title: "WINDOWS"
            tag: root.windows.length + " OPEN"
            sign: Theme.accent
            cells: across
            rows: Math.ceil(n / across)
            selected: win.sel

            Flow {
                width: grid.across * grid.cellWidth

                Repeater {
                    model: root.windows

                    Item {
                        id: card

                        required property var modelData
                        required property int index
                        readonly property bool cur: index === win.sel

                        width: grid.cellWidth
                        height: grid.cellHeight

                        Txt {
                            x: Tokens.s3
                            y: Tokens.s2
                            role: "caption"
                            text: card.index < 9 ? card.index + 1 : ""
                            color: card.cur ? Theme.accent : Qt.alpha(Theme.accent, 0.6)
                        }
                        Txt {
                            anchors.right: parent.right
                            anchors.rightMargin: Tokens.s3
                            y: Tokens.s2
                            role: "caption"
                            text: "WS " + root.workspaceOf(card.modelData)
                            color: Theme.muted
                        }
                        AppIcon {
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: parent.height * 0.2
                            size: Tokens.px(44)
                            appId: card.modelData.appId
                        }
                        Txt {
                            x: Tokens.s3
                            y: parent.height * 0.64
                            width: parent.width - 2 * Tokens.s3
                            elide: Text.ElideRight
                            horizontalAlignment: Text.AlignHCenter
                            role: "label"
                            text: card.modelData.title || card.modelData.appId
                            color: card.cur ? Theme.bright : Theme.fg

                            Redacted {}
                        }
                        Txt {
                            x: Tokens.s3
                            y: parent.height * 0.8
                            width: parent.width - 2 * Tokens.s3
                            elide: Text.ElideRight
                            horizontalAlignment: Text.AlignHCenter
                            role: "caption"
                            text: (card.modelData.appId || "").toUpperCase()
                            color: Theme.muted
                        }

                        PickArea {
                            anchors.fill: parent
                            host: win
                            cursorShape: Qt.PointingHandCursor
                            onPointed: win.sel = card.index
                            onClicked: win.go(card.index)
                        }
                    }
                }
            }
        }

        Txt {
            anchors.horizontalCenter: grid.horizontalCenter
            anchors.top: grid.bottom
            anchors.topMargin: Tokens.s5
            visible: win.wanted
            role: "caption"
            text: "TAB / ← → PICK  ·  ENTER FOCUS  ·  1-9 DIRECT  ·  ESC CLOSE"
            color: Qt.alpha(Theme.accent, 0.6)
        }
    }
}
