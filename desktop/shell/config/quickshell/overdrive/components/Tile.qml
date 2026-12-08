// Toggle tile: glyph, label and a detail line; off it sits dim, on it lights in its sign colour,
// busy it stutters until the change lands
import QtQuick
import qs.theme

Item {
    id: root

    property string glyph: ""
    property string label: ""
    property string detail: busy ? "…" : on ? "ON" : "OFF"
    property bool on: false
    property bool busy: false
    property bool available: true
    // detail covered while redacting, e.g. the Wi-Fi name
    property bool secret: false
    property color sign: Theme.accent
    signal toggled

    implicitWidth: Tokens.px(96)
    implicitHeight: Tokens.px(68)
    opacity: available ? 1 : 0.4

    Chamfer {
        anchors.fill: parent
        topRight: Tokens.cutMid
        fill: root.on ? Theme.surface : Qt.alpha(Theme.bg, 0.6)
        stroke: root.on || root.busy ? root.sign : area.containsMouse && root.available ? Theme.dim : Theme.line
    }

    Neon {
        anchors.fill: parent
        lit: root.on && !root.busy
        buzz: root.busy
        color: root.sign
        dimmed: area.containsMouse && root.available ? 0.85 : 0.6

        Text {
            x: Tokens.s5
            y: Tokens.s4
            text: root.glyph
            color: root.on ? root.sign : Theme.fg
            font.family: Theme.icon
            font.pixelSize: Tokens.px(20)
        }

        Column {
            x: Tokens.s5
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Tokens.s4

            Txt {
                width: root.width - 2 * Tokens.s5
                text: root.label
                color: root.on ? Theme.bright : Theme.fg
                font.family: Theme.ui
                font.pixelSize: Tokens.body
                font.bold: true
                font.letterSpacing: 1
            }

            Txt {
                width: root.width - 2 * Tokens.s5
                role: "caption"
                text: root.detail
                color: root.on || root.busy ? root.sign : Theme.muted

                Redacted { when: root.secret }
            }
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        enabled: root.available && !root.busy
        cursorShape: Qt.PointingHandCursor
        onClicked: root.toggled()
    }
}
