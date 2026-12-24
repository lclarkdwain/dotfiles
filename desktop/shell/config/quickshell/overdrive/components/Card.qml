// Sub-panel inside a Frame: a plain sub frame with a slash run in the edge colour, label top-left
import QtQuick
import qs.theme

Rectangle {
    id: root

    default property alias content: body.data
    property string title: ""
    property string note: ""
    property color edge: Theme.accent
    property int pad: 12

    color: "transparent"

    HudFrame {
        anchors.fill: parent
        sub: true
        sign: root.edge
        fill: Qt.alpha(Theme.surface, 0.8)
    }

    Text {
        id: label
        visible: root.title !== ""
        x: root.pad
        y: 8
        width: parent.width - x - root.pad - (noteLabel.visible ? noteLabel.width + 10 : 0)
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: root.title
        color: Theme.head
        font.family: Theme.mono
        font.pixelSize: 11
        font.letterSpacing: 1.5
    }

    Text {
        id: noteLabel
        visible: root.note !== ""
        anchors.right: parent.right
        anchors.rightMargin: root.pad
        y: 8
        textFormat: Text.PlainText
        text: root.note
        color: Theme.dim
        font.family: Theme.mono
        font.pixelSize: 10
    }

    Item {
        id: body
        anchors.fill: parent
        anchors.leftMargin: root.pad
        anchors.rightMargin: root.pad
        anchors.topMargin: root.title !== "" ? 28 : root.pad
        anchors.bottomMargin: root.pad
    }
}
