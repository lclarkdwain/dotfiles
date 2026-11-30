// Filled danger tag with an icon, for critical states
import QtQuick
import qs.theme

Rectangle {
    id: root

    property alias text: label.text
    property string icon: ""
    property int size: 11

    implicitWidth: row.implicitWidth + 10
    implicitHeight: size + 7
    color: Theme.alert

    Row {
        id: row
        anchors.centerIn: parent
        spacing: 4

        Text {
            visible: root.icon !== ""
            text: root.icon
            color: Theme.crust
            font.family: Theme.mono
            font.pixelSize: root.size
            anchors.verticalCenter: parent.verticalCenter
        }

        Text {
            id: label
            visible: text !== ""
            color: Theme.crust
            font.family: Theme.mono
            font.pixelSize: root.size
            anchors.verticalCenter: parent.verticalCenter
        }
    }
}
