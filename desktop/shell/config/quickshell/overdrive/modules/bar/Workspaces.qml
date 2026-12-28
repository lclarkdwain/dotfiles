// Workspace cells with their windows' icons. Cells that do not fit maxWidth fold into a range cell, whose
// hover drops the rest below it (WorkspacesRest); the focused workspace always keeps its cell. While a
// special workspace is open on this screen the cells slide out and a strip naming it slides in, framed as
// the selected cell; clicking the strip closes it.
import QtQuick
import Quickshell.Hyprland
import qs.components
import qs.services
import qs.theme

Plate {
    id: root

    property var barScreen: null
    property real maxWidth: 100000
    // off: cells without boxes, for an island that draws the selection itself
    property bool framed: true
    // the focused cell's place in this item, for that island
    readonly property Item focusedCell: {
        const i = shown.findIndex(id => Hyprland.workspaces.values.some(w => w.id === id && w.focused));
        return i >= 0 && cellRepeater.count > i ? cellRepeater.itemAt(i) : null;
    }
    // mapToItem is not a binding; reading the positions it depends on re-runs this when they move
    readonly property real selX: {
        const deps = [stage.x, cells.x, root.width, stage.width, focusedCell ? focusedCell.x : 0];
        if (!deps)
            return 0;
        if (inSpecial)
            return specialMain.mapToItem(root, 0, 0).x;
        return focusedCell ? focusedCell.mapToItem(root, 0, 0).x : 0;
    }
    readonly property real selW: inSpecial ? specialMain.width : focusedCell ? focusedCell.width : 0
    // what the island's crosshair centres on while a special workspace is open: its active window, else its glyph
    readonly property Item specialMark: {
        if (!inSpecial)
            return null;
        for (let i = 0; i < specialTasks.count; i++) {
            const t = specialTasks.itemAt(i);
            if (t && t.active)
                return t;
        }
        return specialGlyph;
    }
    readonly property string special: barScreen ? (Hypr.special[barScreen.name] || "") : ""
    readonly property bool inSpecial: special !== ""
    // kept after it closes, so the strip still has its name while it slides out
    property string shownSpecial: ""
    onSpecialChanged: if (special !== "") shownSpecial = special

    readonly property var specialWs: Hyprland.workspaces.values.find(w => w.name === "special:" + shownSpecial) ?? null
    readonly property var monitor: barScreen ? Hyprland.monitorFor(barScreen) : null

    // icons for the special workspaces in hypr/user/toggles.json; anything else gets the diamond
    readonly property var glyphs: ({
        communication: "󰭹",
        music: "󰝚",
        todo: "󰄲",
        sysmon: "󰍛",
        agents: "\u{f06a9}"
    })

    pad: 8

    readonly property string screenName: barScreen ? barScreen.name : ""
    readonly property var ids: {
        let max = 5;
        for (const w of Hyprland.workspaces.values)
            if (w.id > max && w.id < 100)
                max = w.id;
        return Array.from({ length: max }, (_, i) => i + 1);
    }
    // the width a cell will take, to plan before laying them out (WsCell's own layout)
    function estimate(id: int): real {
        const n = Hyprland.toplevels.values.filter(t => t.workspace && t.workspace.id === id).length;
        return 16 + 18 + (Config.bar.windows ? n * 24 : 0);
    }
    // every cell if they fit; otherwise cells in order with room left for the range cell, and the focused
    // workspace swapped in for the last if it was folded
    readonly property var shown: {
        const widths = ids.map(id => estimate(id) + 8);
        if (widths.reduce((a, b) => a + b, 0) <= maxWidth - 2 * pad)
            return ids;
        const room = maxWidth - 2 * pad - 90;
        let used = 0;
        const out = [];
        for (let i = 0; i < ids.length && (out.length === 0 || used + widths[i] <= room); i++) {
            out.push(ids[i]);
            used += widths[i];
        }
        const f = ids.find(id => Hyprland.workspaces.values.some(w => w.id === id && w.focused));
        if (f !== undefined && !out.includes(f))
            out[out.length - 1] = f;
        return out;
    }
    readonly property var rest: ids.filter(id => !shown.includes(id))

    Item {
        id: stage

        anchors.verticalCenter: parent.verticalCenter
        width: root.inSpecial ? specialFace.implicitWidth : cells.implicitWidth
        height: 26
        clip: true

        Behavior on width { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }

        Row {
            id: cells

            y: root.inSpecial ? -stage.height : 0
            opacity: root.inSpecial ? 0 : 1
            spacing: 8

            Behavior on y { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }
            Behavior on opacity { NumberAnimation { duration: 180 } }

            Repeater {
                id: cellRepeater
                model: root.shown
                WsCell {
                    required property int modelData
                    wsId: modelData
                    framed: root.framed
                    anchors.verticalCenter: parent.verticalCenter
                }
            }

            // the range cell: the first and last folded workspace and how many windows they hold
            Item {
                id: range
                visible: root.rest.length > 0
                width: rangeText.implicitWidth + 16
                height: 26
                anchors.verticalCenter: parent.verticalCenter

                readonly property int windows: Hyprland.toplevels.values.filter(t => t.workspace && root.rest.includes(t.workspace.id)).length
                readonly property bool urgent: Hyprland.workspaces.values.some(w => w.urgent && root.rest.includes(w.id))

                Rectangle {
                    anchors.fill: parent
                    color: rangeArea.containsMouse ? Qt.alpha(Theme.accent, 0.12) : "transparent"
                    border.color: Theme.line
                }
                Hatch { anchors.fill: parent; anchors.margins: 1; stripe: Qt.alpha(Theme.accent, 0.18); gap: 6 }
                Rectangle { visible: range.urgent; anchors.right: parent.right; width: 5; height: 5; color: Theme.alert }

                Txt {
                    id: rangeText
                    anchors.centerIn: parent
                    role: "caption"
                    color: Theme.fg
                    text: root.rest.length === 0 ? "" : String(root.rest[0]).padStart(2, "0") + "–" + String(root.rest[root.rest.length - 1]).padStart(2, "0") + " · " + range.windows + " ▾"
                }

                MouseArea {
                    id: rangeArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    readonly property var opts: ({ x: range.mapToItem(null, range.width / 2, 0).x, data: { ids: root.rest } })
                    onContainsMouseChanged: Surfaces.hoverTrigger("workspaces-rest", root.screenName, containsMouse, opts)
                    onClicked: Surfaces.toggle("workspaces-rest", root.screenName, opts)
                }
            }
        }

        Row {
            id: specialFace

            y: root.inSpecial ? 0 : stage.height
            opacity: root.inSpecial ? 1 : 0
            height: stage.height
            spacing: 8

            Behavior on y { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }
            Behavior on opacity { NumberAnimation { duration: 180 } }

            // the overlay as the selected cell: the island frames it and crosses its glyph
            Item {
                id: specialMain
                width: specialRow.implicitWidth + 16
                height: parent.height

                Row {
                    id: specialRow
                    x: 8
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8

                    Text {
                        id: specialGlyph
                        text: root.glyphs[root.shownSpecial] || "◆"
                        color: Theme.bright
                        style: Text.Outline
                        styleColor: Theme.bg
                        font.family: Theme.icon
                        font.pixelSize: 14
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Key {
                        text: root.shownSpecial.toUpperCase()
                        color: Theme.accentHi
                        style: Text.Outline
                        styleColor: Theme.bg
                    }

                    // the count only when the window icons are off
                    Value {
                        visible: !Config.bar.windows
                        text: root.specialWs ? root.specialWs.toplevels.values.length : 0
                        color: Theme.fg
                        style: Text.Outline
                        styleColor: Theme.bg
                        font.pixelSize: 12
                    }

                    Repeater {
                        id: specialTasks
                        model: Config.bar.windows && root.specialWs ? root.specialWs.toplevels.values : []

                        Item {
                            id: stask
                            required property var modelData
                            readonly property bool active: (modelData.wayland?.activated ?? modelData.activated) === true
                            width: 18
                            height: 22
                            anchors.verticalCenter: parent.verticalCenter

                            AppIcon {
                                anchors.centerIn: parent
                                size: 16
                                appId: stask.modelData.wayland ? stask.modelData.wayland.appId : (stask.modelData.lastIpcObject?.class ?? "")
                            }

                            MouseArea {
                                anchors.fill: parent
                                acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                                cursorShape: Qt.PointingHandCursor
                                onClicked: m => {
                                    const w = stask.modelData.wayland;
                                    if (!w)
                                        return;
                                    if (m.button === Qt.MiddleButton)
                                        w.close();
                                    else
                                        Hypr.focusWindow(w, true);
                                }
                            }
                        }
                    }
                }
            }

            // the workspace underneath, which comes back when this closes
            Key {
                text: "↩ " + (root.monitor && root.monitor.activeWorkspace ? String(root.monitor.activeWorkspace.id).padStart(2, "0") : "--")
                color: Theme.dim
                font.letterSpacing: 1
            }
        }

        MouseArea {
            anchors.fill: parent
            enabled: root.inSpecial
            cursorShape: Qt.PointingHandCursor
            onClicked: Hypr.toggleSpecial(root.special)
        }
    }
}
