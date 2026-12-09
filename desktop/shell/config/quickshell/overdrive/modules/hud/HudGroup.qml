// A group of HUD readouts: a coral title, then [label, value, flag] rows, label left and value right; flag
// true or "WARN" shows the value in warn, "ALERT" in alert
import QtQuick
import qs.components
import qs.theme

Column {
    id: group

    property string title
    property var rows: []
    property color sign: Theme.accent

    spacing: Tokens.s1

    Txt { visible: group.title !== ""; role: "caption"; text: group.title; color: Theme.glitch; bottomPadding: Tokens.s1 }
    Repeater {
        model: group.rows
        Item {
            id: row
            required property var modelData
            width: group.width
            height: Tokens.px(17)
            Txt { id: label; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: row.modelData[0]; color: Qt.alpha(group.sign, 0.7) }
            Txt {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, row.width - label.implicitWidth - Tokens.s4)
                horizontalAlignment: Text.AlignRight
                elide: Text.ElideRight
                role: "label"
                text: row.modelData[1]
                color: row.modelData[2] === "ALERT" ? Theme.alert : row.modelData[2] ? Theme.warn : Theme.bright
            }
        }
    }
}
