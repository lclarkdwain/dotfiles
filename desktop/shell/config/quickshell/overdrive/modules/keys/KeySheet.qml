// The cheat sheet's body: a Draft frame whose three cells are the columns of bind groups
import QtQuick
import qs.components
import qs.services
import qs.theme

Draft {
    id: root

    // [[{ name, items: [{ label, keys: [[cap, ...], ...] }] }], x3]
    property var columns: [[], [], []]
    property int count: 0
    // the grid: every row the same height, and each column's modifier and key widths
    readonly property real rowH: Tokens.px(26)
    readonly property real modW: Tokens.px(128)
    readonly property real keyW: Tokens.px(84)
    readonly property real inset: Tokens.s5
    // each column as rows: a heading, a bind's first combo, or an alternative; a blank row between groups
    readonly property var rows: columns.map(groups => {
        const out = [];
        groups.forEach((g, i) => {
            if (i > 0)
                out.push({ kind: "gap" });
            out.push({ kind: "head", text: g.name });
            for (const it of g.items)
                it.keys.forEach((combo, j) => out.push({
                    kind: "bind",
                    text: j === 0 ? it.label : "",
                    mods: combo.slice(0, -1).join(" "),
                    key: combo[combo.length - 1],
                    alt: j > 0
                }));
        });
        return out;
    })
    readonly property int depth: Math.max(0, ...rows.map(r => r.length))
    // rows enough to fill the sheet, each with how far its lines are from text, in rows, per sub-column:
    // under the action (a), the modifiers (m) and the key (k), and the lines between them
    readonly property int total: Math.max(depth, Math.ceil((height - head - 2) / rowH))
    readonly property var grid: rows.map(col => {
        const out = col.slice();
        while (out.length < total)
            out.push({ kind: "gap" });
        const near = has => out.map((_, i) => {
            let d = 99;
            out.forEach((r, j) => {
                if (has(r))
                    d = Math.min(d, Math.abs(i - j));
            });
            return d;
        });
        const a = near(r => r.kind === "head" || (r.kind === "bind" && r.text !== ""));
        const m = near(r => r.kind === "bind" && r.mods !== "");
        const k = near(r => r.kind === "bind");
        const under = (d, i) => Math.min(d[i], i + 1 < out.length ? d[i + 1] : 99);
        return out.map((r, i) => Object.assign({}, r, {
            ua: under(a, i),
            um: under(m, i),
            uk: under(k, i),
            vm: Math.min(a[i], m[i]),
            vk: Math.min(m[i], k[i])
        }));
    })
    // a grid line's strength by its distance from text, in rows
    function fade(d) {
        return [1, 0.3, 0.1][d] ?? 0.03;
    }
    readonly property color gridColor: Qt.alpha(sign, 0.3)

    readonly property alias scroller: list

    title: "KEYBINDS"
    tag: count + " BINDS · HYPR/KEYS/BINDS.LUA"
    sign: Theme.accent
    cells: 3

    // swallow clicks inside the sheet
    MouseArea {
        width: parent.width
        height: root.height - root.head - 2
    }

    Flickable {
        id: list

        // reaches left by the overshoot, so a group corner's line can cross the first column's edge
        x: -root.over
        width: parent.width + root.over
        height: root.height - root.head - 2
        clip: true
        contentHeight: root.total * root.rowH
        boundsBehavior: Flickable.StopAtBounds

        Row {
            x: root.over

            Repeater {
                model: root.grid

                Column {
                    id: column

                    required property var modelData

                    width: root.cellWidth

                    Repeater {
                        model: column.modelData

                        Item {
                            id: row

                            required property var modelData
                            required property int index

                            width: column.width
                            height: root.rowH

                            readonly property real mx: width - root.inset - root.keyW - root.modW
                            readonly property real kx: width - root.inset - root.keyW
                            Rectangle { y: root.rowH - 1; width: row.mx; height: 1; color: root.gridColor; opacity: root.fade(row.modelData.ua) }
                            Rectangle { x: row.mx; y: root.rowH - 1; width: root.modW; height: 1; color: root.gridColor; opacity: root.fade(row.modelData.um) }
                            Rectangle { x: row.kx; y: root.rowH - 1; width: row.width - row.kx; height: 1; color: root.gridColor; opacity: root.fade(row.modelData.uk) }
                            Rectangle { x: row.mx; width: 1; height: root.rowH; color: root.gridColor; opacity: root.fade(row.modelData.vm) }
                            Rectangle { x: row.kx; width: 1; height: root.rowH; color: root.gridColor; opacity: root.fade(row.modelData.vk) }

                            // a group's corner: the lines meeting over its title overshoot it, then fade in steps
                            // as they run right and down
                            Item {
                                visible: row.modelData.kind === "head" && row.index > 0
                                y: -1
                                Rectangle { x: -root.over; width: root.over + 1; height: 1; color: Qt.alpha(root.sign, 0.9) }
                                Rectangle { y: -root.over; width: 1; height: root.over + 1; color: Qt.alpha(root.sign, 0.9) }
                                Repeater {
                                    model: [0.9, 0.6, 0.35, 0.15]
                                    Rectangle {
                                        required property real modelData
                                        required property int index
                                        y: 1 + index * Tokens.s2
                                        width: 1
                                        height: Tokens.s2
                                        color: Qt.alpha(root.sign, modelData)
                                    }
                                }
                                Repeater {
                                    model: [0.9, 0.65, 0.45, 0.28, 0.15, 0.06]
                                    Rectangle {
                                        required property real modelData
                                        required property int index
                                        x: 1 + index * Tokens.s3
                                        width: Tokens.s3
                                        height: 1
                                        color: Qt.alpha(root.sign, modelData)
                                    }
                                }
                            }

                            Txt {
                                visible: row.modelData.kind === "head"
                                x: root.inset
                                anchors.verticalCenter: parent.verticalCenter
                                role: "label"
                                text: row.modelData.text || ""
                                color: Theme.glitch
                            }
                            Txt {
                                visible: row.modelData.kind === "bind"
                                x: root.inset
                                width: parent.width - 2 * root.inset - root.keyW - root.modW - Tokens.s3
                                anchors.verticalCenter: parent.verticalCenter
                                elide: Text.ElideRight
                                role: "body"
                                text: row.modelData.text || ""
                                color: Theme.fg
                            }
                            Txt {
                                visible: row.modelData.kind === "bind"
                                anchors.right: parent.right
                                anchors.rightMargin: root.inset + root.keyW + Tokens.s3
                                anchors.verticalCenter: parent.verticalCenter
                                role: "caption"
                                font.pixelSize: Tokens.px(12)
                                text: row.modelData.mods || ""
                                color: Qt.alpha(row.modelData.alt ? Theme.glitch : root.sign, 0.6)
                            }
                            Txt {
                                visible: row.modelData.kind === "bind"
                                x: parent.width - root.inset - root.keyW + Tokens.s3
                                width: root.keyW - 2 * Tokens.s2
                                anchors.verticalCenter: parent.verticalCenter
                                elide: Text.ElideRight
                                role: "label"
                                text: row.modelData.key || ""
                                color: row.modelData.alt ? Theme.glitch : Theme.bright
                            }
                        }
                    }
                }
            }
        }
    }
}
