// Keybind cheat sheet: every kb* setting in hypr/variables.lua, with user/vars.lua overrides, under its heading
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    readonly property string hypr: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/hypr"
    // these are a modifier only; the bind is that modifier plus a workspace number
    readonly property var numbered: ["kbGoToWs", "kbGoToWsGroup", "kbMoveWinToWs", "kbMoveWinToWsGroup"]
    readonly property var pretty: ({
            mouse_down: "WHEEL ↓",
            mouse_up: "WHEEL ↑",
            page_down: "PGDN",
            page_up: "PGUP",
            super_l: "SUPER",
            grave: "`",
            backslash: "\\",
            slash: "/",
            minus: "-",
            equal: "=",
            comma: ",",
            period: ".",
            escape: "ESC",
            delete: "DEL",
            backspace: "BKSP",
            up: "↑",
            down: "↓",
            left: "←",
            right: "→"
        })

    function words(name) {
        return name.replace(/^kb/, "").replace(/([a-z])([A-Z])/g, "$1 $2").replace(/\bWs\b/g, "Workspace").replace(/\bWin\b/g, "Window").toUpperCase();
    }

    function keysOf(name, value) {
        return (value.match(/"[^"]*"/g) || []).map(q => {
            const parts = q.slice(1, -1).split("+").map(k => k.trim()).filter(k => k !== "").map(k => root.pretty[k.toLowerCase()] || k.toUpperCase()).filter((k, i, all) => k !== all[i - 1]);
            if (root.numbered.includes(name))
                parts.push("1-9");
            return parts;
        });
    }

    // [{ name, items: [{ label, keys: [[cap, ...], ...] }] }]
    readonly property var groups: {
        const over = {};
        for (const line of user.text().split("\n")) {
            const m = line.match(/^\s*(kb\w+)\s*=\s*(.+)$/);
            if (m)
                over[m[1]] = m[2];
        }
        const out = [];
        let cur = null;
        let started = false;
        for (const line of base.text().split("\n")) {
            // only the keybind section; the first binds there are workspace modifiers with no heading
            if (line.includes("KEYBINDS")) {
                started = true;
                cur = {
                    name: "WORKSPACE NUMBERS",
                    items: []
                };
                out.push(cur);
                continue;
            }
            if (!started)
                continue;
            const h = line.match(/^\s*--\s+([A-Za-z][A-Za-z ,&]{2,34})\s*$/);
            if (h && !h[1].includes(",")) {
                cur = {
                    name: h[1].toUpperCase(),
                    items: []
                };
                out.push(cur);
                continue;
            }
            const m = line.match(/^\s*(kb\w+)\s*=\s*(.+)$/);
            if (!m)
                continue;
            cur.items.push({
                label: root.words(m[1]),
                keys: root.keysOf(m[1], over[m[1]] || m[2])
            });
        }
        return out.filter(g => g.items.length > 0);
    }

    // the groups dealt into three columns, each to whichever is shortest so far
    readonly property var columns: {
        const cols = [[], [], []], heights = [0, 0, 0];
        for (const g of groups) {
            const i = heights.indexOf(Math.min(...heights));
            cols[i].push(g);
            heights[i] += 2 + g.items.reduce((n, it) => n + Math.max(1, it.keys.length), 0);
        }
        return cols;
    }

    ShellAction {
        name: "keys"
        description: "Toggle the keybind cheat sheet"
        onTriggered: Panels.toggle("keys")
    }

    FileView {
        id: base
        path: root.hypr + "/variables.lua"
    }

    FileView {
        id: user
        path: root.hypr + "/user/vars.lua"
    }

    PanelOverlay {
        id: win

        name: "keys"
        backdrop: Qt.alpha(Theme.crust, 0.88)

        onWantedChanged: {
            if (wanted) {
                base.reload();
                user.reload();
                list.contentY = 0;
            }
        }

        Frame {
            id: frame

            anchors.centerIn: parent
            width: Math.min(parent.width - 80, 1320)
            height: parent.height - 100
            title: "KEYBINDS"
            subtitle: "FROM HYPR/VARIABLES.LUA"

            // swallow clicks inside the sheet
            MouseArea {
                anchors.fill: parent
            }

            Flickable {
                id: list

                anchors.fill: parent
                clip: true
                contentHeight: flow.implicitHeight
                boundsBehavior: Flickable.StopAtBounds

                Row {
                    id: flow

                    width: list.width
                    spacing: 28

                    Repeater {
                        model: root.columns

                        Column {
                            id: column

                            required property var modelData

                            width: (flow.width - 2 * flow.spacing) / 3
                            spacing: 18

                            Repeater {
                                model: column.modelData

                                Column {
                                    id: group

                                    required property var modelData

                                    width: column.width
                                    spacing: 4

                                    Heading {
                                        text: group.modelData.name
                                        bottomPadding: 4
                                    }

                                    Repeater {
                                        model: group.modelData.items

                                        Item {
                                            id: bind

                                            required property var modelData

                                            width: group.width
                                            height: Math.max(20, caps.implicitHeight)

                                            Text {
                                                anchors.left: parent.left
                                                anchors.right: caps.left
                                                anchors.rightMargin: 10
                                                anchors.verticalCenter: parent.verticalCenter
                                                elide: Text.ElideRight
                                                text: bind.modelData.label
                                                color: Theme.fg
                                                font.family: Theme.ui
                                                font.pixelSize: 14
                                                font.bold: true
                                            }

                                            // each alternative on its own line, keys as caps
                                            Column {
                                                id: caps

                                                anchors.right: parent.right
                                                anchors.verticalCenter: parent.verticalCenter
                                                spacing: 3

                                                Repeater {
                                                    model: bind.modelData.keys

                                                    Row {
                                                        id: combo

                                                        required property var modelData

                                                        anchors.right: parent.right
                                                        spacing: 3

                                                        Repeater {
                                                            model: combo.modelData

                                                            Rectangle {
                                                                required property string modelData

                                                                width: cap.implicitWidth + 10
                                                                height: 18
                                                                color: Theme.surface
                                                                border.color: Theme.line

                                                                Text {
                                                                    id: cap
                                                                    anchors.centerIn: parent
                                                                    text: parent.modelData
                                                                    color: Theme.accent
                                                                    font.family: Theme.mono
                                                                    font.pixelSize: 11
                                                                }
                                                            }
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
