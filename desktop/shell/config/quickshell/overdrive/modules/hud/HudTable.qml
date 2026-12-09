// A HUD table: a coral title, dim column heads, then rows of cells. columns: [{ head, w (share of the width),
// right }]; rows: [{ cells, flag }], flag true or "WARN" shows the row's cells in warn, "ALERT" in alert; a row
// { group } is a heading across the table, and the rows under it are indented.
import QtQuick
import qs.components
import qs.theme

Column {
    id: table

    property string title
    property var columns: []
    property var rows: []
    property string empty: ""
    property color sign: Theme.accent

    readonly property real total: columns.reduce((s, c) => s + c.w, 0) || 1

    spacing: Tokens.s1

    Txt { visible: table.title !== ""; role: "caption"; text: table.title; color: Theme.glitch; bottomPadding: Tokens.s1 }

    Row {
        Repeater {
            model: table.columns
            Txt {
                id: head
                required property var modelData
                required property int index
                width: table.width * modelData.w / table.total
                leftPadding: index > 0 && !modelData.right ? Tokens.s6 : 0
                horizontalAlignment: modelData.right ? Text.AlignRight : Text.AlignLeft
                role: "caption"
                font.pixelSize: Tokens.px(9)
                text: head.modelData.head
                color: Theme.dim
            }
        }
    }

    readonly property bool grouped: rows.some(r => r.group !== undefined)

    Repeater {
        model: table.rows
        Row {
            id: line
            required property var modelData
            readonly property bool heading: modelData.group !== undefined
            readonly property color ink: modelData.flag === "ALERT" ? Theme.alert : modelData.flag ? Theme.warn : Theme.bright
            height: Tokens.px(17)

            Txt {
                visible: line.heading
                anchors.verticalCenter: parent.verticalCenter
                width: table.width
                elide: Text.ElideRight
                role: "label"
                text: line.heading ? line.modelData.group : ""
                color: table.sign
            }

            Repeater {
                model: line.heading ? [] : line.modelData.cells
                Txt {
                    id: cell
                    required property var modelData
                    required property int index
                    readonly property var col: table.columns[index] || { w: 1 }
                    anchors.verticalCenter: parent.verticalCenter
                    width: table.width * col.w / table.total
                    rightPadding: col.right ? 0 : Tokens.s3
                    leftPadding: cell.index > 0 && !col.right ? Tokens.s6 : cell.index === 0 && table.grouped ? Tokens.s5 : 0
                    horizontalAlignment: col.right ? Text.AlignRight : Text.AlignLeft
                    elide: Text.ElideRight
                    role: cell.index === 0 ? "label" : "caption"
                    text: cell.modelData
                    color: cell.index === 0 ? line.ink : line.modelData.flag ? line.ink : Qt.alpha(table.sign, 0.75)
                }
            }
        }
    }

    Txt { visible: table.rows.length === 0 && table.empty !== ""; role: "caption"; text: table.empty; color: Theme.muted }
}
