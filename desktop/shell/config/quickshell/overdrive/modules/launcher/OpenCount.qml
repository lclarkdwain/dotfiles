// How many windows an app has open: one upright segment each, up to four, then the count
import QtQuick
import qs.components
import qs.theme

Row {
    id: root

    property int count: 0
    // the segments alone, for a small cell
    property bool brief: false

    visible: count > 0
    spacing: Tokens.s3

    Row {
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2
        Repeater {
            model: Math.min(4, root.count)
            Rectangle { width: root.brief ? 3 : 4; height: root.brief ? 8 : 11; color: Theme.accent }
        }
    }
    Txt {
        visible: !root.brief
        anchors.verticalCenter: parent.verticalCenter
        role: "caption"
        text: root.count + " OPEN"
        color: Theme.accent
    }
}
