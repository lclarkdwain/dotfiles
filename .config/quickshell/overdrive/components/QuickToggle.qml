// Square toggle tile: glyph, label and state line; filled when on, dimmed when unavailable
import QtQuick
import qs.theme

Rectangle {
    id: root

    property string glyph: ""
    property string label: ""
    property string detail: on ? "ON" : "OFF"
    property bool on: false
    property bool available: true
    signal toggled

    width: 92
    height: 66
    color: on ? Theme.accent : area.containsMouse && available ? Qt.alpha(Theme.accent, 0.15) : Qt.alpha(Theme.surface, 0.8)
    border.color: on ? Theme.accent : Theme.line
    opacity: available ? 1 : 0.45

    Text {
        x: 10
        y: 8
        text: root.glyph
        color: root.on ? Theme.bg : Theme.accentHi
        font.family: Theme.mono
        font.pixelSize: 20
    }

    Column {
        x: 10
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 7
        spacing: 0

        Text {
            text: root.label
            color: root.on ? Theme.bg : Theme.fg
            font.family: Theme.ui
            font.pixelSize: 12
            font.bold: true
            font.letterSpacing: 1
        }

        Text {
            width: root.width - 14
            elide: Text.ElideRight
            text: root.detail
            color: root.on ? Theme.surface : Theme.dim
            font.family: Theme.mono
            font.pixelSize: 9
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        enabled: root.available
        cursorShape: Qt.PointingHandCursor
        onClicked: root.toggled()
    }
}
