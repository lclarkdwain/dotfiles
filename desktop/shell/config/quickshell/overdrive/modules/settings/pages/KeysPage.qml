// Every keybind, searchable by what it does or by its keys, from the list hypr/keys/binds.lua writes on each
// config load. Read-only: a bind changes in hypr/user/vars.lua by its id, which each row shows.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string query: search.text.toLowerCase().trim()
    // [{ name, items: [{ id, label, keys: ["SUPER + V", ...], numbered }] }]
    readonly property var groups: {
        let data;
        try {
            data = JSON.parse(binds.text());
        } catch (e) {
            return [];
        }
        const words = query.split(/\s+/).filter(w => w !== "");
        return data.map(g => ({
            name: g.name.toUpperCase(),
            items: g.binds.filter(b => {
                const hay = (b.label + " " + b.id + " " + b.keys.join(" ") + " " + g.name).toLowerCase();
                return words.every(w => hay.includes(w));
            }).map(b => ({ id: b.id, label: b.label.toUpperCase(), keys: b.keys.map(k => KeyNames.caps(k, b.numbered).join(" + ")) }))
        })).filter(g => g.items.length > 0);
    }
    readonly property int count: groups.reduce((n, g) => n + g.items.length, 0)

    FileView {
        id: binds
        watchChanges: true
        onFileChanged: reload()
        path: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-keybinds.json"
        printErrors: false
    }

    Row {
        width: parent.width
        spacing: 8

        Field {
            id: search
            width: Math.min(Tokens.px(420), parent.width - sheet.width - 8)
            hint: "SEARCH BY ACTION OR KEY: CLIPBOARD, SUPER + V"
        }
        Button {
            id: sheet
            text: "OPEN CHEAT SHEET"
            onClicked: Panels.toggle("keys")
        }
    }

    Note {
        text: root.query === "" ? root.count + " KEYBINDS. CHANGE ONE IN HYPR/USER/VARS.LUA: binds = { <id> = \"SUPER + X\" }"
            : root.count === 0 ? "NOTHING MATCHES" : root.count + " MATCH"
    }

    Repeater {
        model: root.groups

        SettingsSection {
            id: group
            required property var modelData
            title: modelData.name
            spacing: 2

            Repeater {
                model: group.modelData.items

                Item {
                    id: bind
                    required property var modelData
                    width: parent.width
                    height: Math.max(Tokens.px(30), caps.height + 8)

                    Txt {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(Tokens.px(290), parent.width - caps.width - Tokens.s5)
                        elide: Text.ElideRight
                        role: "body"
                        font.bold: true
                        text: bind.modelData.label + "   "
                    }
                    Txt {
                        anchors.verticalCenter: parent.verticalCenter
                        x: Tokens.px(300)
                        role: "caption"
                        text: bind.modelData.id
                    }
                    Column {
                        id: caps
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 3
                        Repeater {
                            model: bind.modelData.keys
                            Rectangle {
                                required property string modelData
                                anchors.right: parent.right
                                width: cap.implicitWidth + 12
                                height: Tokens.px(20)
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
