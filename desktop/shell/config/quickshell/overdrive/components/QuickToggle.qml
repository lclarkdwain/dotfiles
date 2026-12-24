// Toggle tile: glyph, label and state line; off it sits dim, on it lights up in its sign colour
import QtQuick
import qs.theme

Item {
    id: root

    property string glyph: ""
    property string label: ""
    property string detail: on ? "ON" : "OFF"
    property bool on: false
    property bool available: true
    // detail covered while redacting, e.g. the Wi-Fi name
    property bool secret: false
    property color sign: Theme.accent
    signal toggled

    width: 92
    height: 66
    opacity: available ? 1 : 0.4

    Chamfer {
        anchors.fill: parent
        topRight: 8
        fill: root.on ? Theme.surface : Qt.alpha(Theme.bg, 0.6)
        stroke: root.on ? root.sign : area.containsMouse && root.available ? Theme.dim : Theme.line
    }

    Neon {
        anchors.fill: parent
        lit: root.on
        color: root.sign
        dimmed: area.containsMouse && root.available ? 0.85 : 0.6

        Text {
            x: 10
            y: 8
            text: root.glyph
            color: root.on ? root.sign : Theme.fg
            font.family: Theme.icon
            font.pixelSize: 20
        }

        Column {
            x: 10
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 7

            Text {
                text: root.label
                color: root.on ? Theme.bright : Theme.fg
                font.family: Theme.ui
                font.pixelSize: 13
                font.bold: true
                font.letterSpacing: 1
            }

            Text {
                width: root.width - 14
                elide: Text.ElideRight
                textFormat: Text.PlainText
                text: root.detail
                color: root.on ? root.sign : Theme.muted
                font.family: Theme.mono
                font.pixelSize: 10

                Redacted { when: root.secret }
            }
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
