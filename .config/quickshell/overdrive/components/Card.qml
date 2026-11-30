// Sub-panel inside a Frame: surface plate, thin border, accent bar on the left, label top-left
import QtQuick
import qs.theme

Rectangle {
    id: root

    default property alias content: body.data
    property string title: ""
    property string note: ""
    property color edge: Theme.accent
    property int pad: 12

    color: Qt.alpha(Theme.surface, 0.8)
    border.color: Theme.line

    Rectangle {
        width: 3
        height: parent.height
        color: root.edge
    }

    Text {
        id: label
        visible: root.title !== ""
        x: root.pad + 2
        y: 8
        width: parent.width - x - root.pad - (noteLabel.visible ? noteLabel.width + 10 : 0)
        elide: Text.ElideRight
        text: root.title
        color: Theme.muted
        font.family: Theme.ui
        font.pixelSize: 11
        font.bold: true
        font.letterSpacing: 2
    }

    Text {
        id: noteLabel
        visible: root.note !== ""
        anchors.right: parent.right
        anchors.rightMargin: root.pad
        y: 8
        text: root.note
        color: Theme.dim
        font.family: Theme.mono
        font.pixelSize: 10
    }

    Item {
        id: body
        anchors.fill: parent
        anchors.leftMargin: root.pad + 2
        anchors.rightMargin: root.pad
        anchors.topMargin: root.title !== "" ? 28 : root.pad
        anchors.bottomMargin: root.pad
    }
}
