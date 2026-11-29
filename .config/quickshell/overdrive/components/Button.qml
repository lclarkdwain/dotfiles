// Outlined text button; danger turns it red
import QtQuick
import qs.theme

Rectangle {
    id: root

    property string text: ""
    property bool danger: false
    property bool primary: false
    property bool enabled: true
    signal clicked

    readonly property color edge: danger ? Theme.alert : Theme.accent

    implicitWidth: label.implicitWidth + 22
    implicitHeight: 26
    opacity: enabled ? 1 : 0.4
    color: primary ? edge : area.containsMouse && enabled ? Qt.alpha(edge, 0.18) : "transparent"
    border.color: edge

    Text {
        id: label
        anchors.centerIn: parent
        text: root.text
        color: root.primary ? Theme.bg : root.danger ? Theme.alert : Theme.fg
        font.family: Theme.ui
        font.pixelSize: 11
        font.bold: true
        font.letterSpacing: 1
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        enabled: root.enabled
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
}
