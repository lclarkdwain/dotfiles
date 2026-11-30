// Outlined text button with a cut corner; hover lights its label, primary stays lit, danger is red
import QtQuick
import qs.theme

Item {
    id: root

    property string text: ""
    property bool danger: false
    property bool primary: false
    property bool enabled: true
    signal clicked

    readonly property color edge: danger ? Theme.alert : Theme.accent

    implicitWidth: label.implicitWidth + 24
    implicitHeight: 28
    opacity: enabled ? 1 : 0.4

    Chamfer {
        anchors.fill: parent
        topRight: 6
        fill: root.primary ? Theme.surface : "transparent"
        stroke: root.primary || area.containsMouse && root.enabled ? root.edge : Theme.line
    }

    Neon {
        anchors.fill: parent
        lit: root.primary || area.containsMouse && root.enabled
        color: root.edge
        dimmed: 1

        Text {
            id: label
            anchors.centerIn: parent
            text: root.text
            color: root.danger ? Theme.alert : root.primary || area.containsMouse ? root.edge : Theme.fg
            font.family: Theme.ui
            font.pixelSize: 13
            font.bold: true
            font.letterSpacing: 1
        }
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
