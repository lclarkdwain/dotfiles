// One setting: label and description on the left, its control on the right
import QtQuick
import qs.theme

Item {
    id: root

    property string label: ""
    property string description: ""
    default property alias control: slot.data

    implicitHeight: Math.max(text.implicitHeight, slot.childrenRect.height) + 14
    width: parent ? parent.width : 0

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: Qt.alpha(Theme.line, 0.7)
    }

    Column {
        id: text
        anchors.left: parent.left
        anchors.right: slot.left
        anchors.rightMargin: 16
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2

        Text {
            width: parent.width
            text: root.label
            color: Theme.fg
            font.family: Theme.ui
            font.pixelSize: 14
            font.bold: true
            font.letterSpacing: 1
        }

        Text {
            width: parent.width
            visible: root.description !== ""
            text: root.description
            wrapMode: Text.Wrap
            color: Theme.muted
            font.family: Theme.ui
            font.pixelSize: 13
        }
    }

    Item {
        id: slot
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: childrenRect.width
        height: childrenRect.height
    }
}
