// Previous, play/pause, next for Media.player
import QtQuick
import qs.services
import qs.theme

Row {
    id: root

    property int buttonWidth: 38
    property int buttonHeight: 30
    property int glyphSize: 16

    spacing: 10

    Repeater {
        model: [
            { glyph: "󰒮", action: "previous" },
            { glyph: Media.playing ? "󰏤" : "󰐊", action: "toggle" },
            { glyph: "󰒭", action: "next" }
        ]

        Rectangle {
            id: button

            required property var modelData

            width: root.buttonWidth
            height: root.buttonHeight
            color: area.containsMouse ? Qt.alpha(Theme.accent, 0.16) : "transparent"
            border.color: modelData.action === "toggle" ? Theme.accent : Theme.line

            Text {
                anchors.centerIn: parent
                text: button.modelData.glyph
                color: Theme.fg
                font.family: Theme.icon
                font.pixelSize: root.glyphSize
            }

            MouseArea {
                id: area
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    const p = Media.player;
                    if (!p)
                        return;
                    if (button.modelData.action === "previous")
                        p.previous();
                    else if (button.modelData.action === "next")
                        p.next();
                    else
                        p.togglePlaying();
                }
            }
        }
    }
}
