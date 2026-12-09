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
    // one row of key caps per combo
    function keysOf(keys, numbered) {
        return keys.map(combo => KeyNames.caps(combo, numbered));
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
        frame: sheet
        backdrop: Qt.alpha(Theme.crust, 0.88)

        onWantedChanged: {
            if (wanted) {
                binds.reload();
                sheet.scroller.contentY = 0;
            }
        }

        KeySheet {
            id: sheet

            anchors.centerIn: parent
            width: Math.min(parent.width - Tokens.px(80), Tokens.px(1320))
            height: parent.height - Tokens.px(100)
            shown: win.wanted
            tvOff: true
            columns: root.columns
            count: root.groups.reduce((n, g) => n + g.items.length, 0)
        }
    }
}
