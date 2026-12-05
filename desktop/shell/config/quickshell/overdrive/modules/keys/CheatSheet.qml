// Keybind cheat sheet: the binds hypr/keys/binds.lua registered, overrides included, in its groups
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    // written by hypr/keys/binds.lua each time Hyprland loads its config
    readonly property string source: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-keybinds.json"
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

    // one row of key caps per combo; a numbered bind is its modifier plus 1-9
    function keysOf(keys, numbered) {
        return keys.map(combo => {
            const parts = combo.split("+").map(k => k.trim()).filter(k => k !== "").map(k => root.pretty[k.toLowerCase()] || k.toUpperCase()).filter((k, i, all) => k !== all[i - 1]);
            if (numbered)
                parts.push("1-9");
            return parts;
        });
    }

    // [{ name, items: [{ label, keys: [[cap, ...], ...] }] }]
    readonly property var groups: {
        let data;
        try {
            data = JSON.parse(binds.text());
        } catch (e) {
            return [];
        }
        return data.map(g => ({
                    name: g.name.toUpperCase(),
                    items: g.binds.map(b => ({
                                label: b.label.toUpperCase(),
                                keys: root.keysOf(b.keys, b.numbered)
                            }))
                }));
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
        id: binds
        path: root.source
    }

    PanelOverlay {
        id: win

        name: "keys"
        backdrop: Qt.alpha(Theme.crust, 0.88)

        onWantedChanged: {
            if (wanted) {
                binds.reload();
                list.contentY = 0;
            }
        }

        Frame {
            id: frame

            anchors.centerIn: parent
            width: Math.min(parent.width - 80, 1320)
            height: parent.height - 100
            title: "KEYBINDS"
            subtitle: "FROM HYPR/KEYS/BINDS.LUA"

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
