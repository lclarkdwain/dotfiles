// Bars from Media.levels (0..100 each)
import QtQuick
import qs.services
import qs.theme

Row {
    id: root

    property int count: 28

    spacing: 2

    Repeater {
        model: root.count

        Rectangle {
            required property int index
            readonly property real level: (Media.levels[index] || 0) / 100

            width: (root.width - (root.count - 1) * root.spacing) / root.count
            height: Math.max(2, level * root.height)
            anchors.bottom: parent.bottom
            color: Theme.sign.audio
            opacity: 0.3 + 0.7 * level
        }
    }
}
