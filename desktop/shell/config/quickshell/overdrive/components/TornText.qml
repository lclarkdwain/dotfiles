// Text cut into fixed bands, glitch colour above and accent below, with a hairline of debris
import QtQuick
import qs.theme

Item {
    id: root

    property string text: ""
    property font font
    // band edges as fractions of the height, sideways shift in pixels, and tint
    property var bands: [
        { from: 0, to: 0.44, dx: 0, tint: "glitch" },
        { from: 0.44, to: 0.53, dx: 2, tint: "glitch" },
        { from: 0.53, to: 0.6, dx: -1, tint: "accent" },
        { from: 0.6, to: 1, dx: 0, tint: "accent" }
    ]

    implicitWidth: probe.implicitWidth + 4
    implicitHeight: probe.implicitHeight

    Text {
        id: probe
        visible: false
        text: root.text
        font: root.font
    }

    Repeater {
        model: root.bands

        Item {
            required property var modelData

            x: -4
            y: Math.round(modelData.from * root.height)
            width: root.width + 8
            height: Math.round(modelData.to * root.height) - y
            clip: true

            Text {
                x: 4 + parent.modelData.dx
                y: -parent.y
                text: root.text
                font: root.font
                color: parent.modelData.tint === "glitch" ? Theme.glitch : Theme.accent
            }
        }
    }

    Rectangle {
        x: probe.implicitWidth + 2
        y: Math.round(root.height * 0.44)
        width: 7
        height: 1
        color: Theme.glitch
    }
}
