// A ring of ticks round the lock's dial, one per key typed: the newest flashes as it lights. Wrong turns the
// whole ring red, checking sweeps it amber, right turns it green.
import QtQuick
import qs.theme

Item {
    id: root

    required property var auth
    property int count: 32
    property real radius: width / 2

    readonly property int n: auth.buffer.length
    readonly property color tone: auth.granted ? auth.success : auth.denied ? Theme.alert : auth.busy ? Theme.sign.power : Theme.accent
    // the tick that sweeps round while checking
    property int sweep: 0

    Timer {
        interval: 40
        repeat: true
        running: root.auth.busy
        onTriggered: root.sweep = (root.sweep + 1) % root.count
    }

    Repeater {
        model: root.count

        Rectangle {
            id: tick
            required property int index
            // lit by a key, or all of them once it is decided
            readonly property bool lit: root.auth.granted || root.auth.denied || (root.auth.busy ? (root.sweep - index + root.count) % root.count < 4 : index < Math.min(root.n, root.count))
            readonly property bool newest: !root.auth.busy && !root.auth.denied && !root.auth.granted && index === Math.min(root.n, root.count) - 1
            property real flash: 0

            x: root.width / 2 - width / 2
            y: root.height / 2 - root.radius
            width: newest ? 3 : 2
            height: 10
            transformOrigin: Item.Center
            transform: Rotation {
                origin.x: tick.width / 2
                origin.y: root.radius
                angle: tick.index * 360 / root.count
            }
            color: lit ? Qt.lighter(root.tone, 1 + 0.6 * flash) : Qt.alpha(root.tone, 0.16)
            onNewestChanged: if (newest)
                flashAnim.restart()
            NumberAnimation on flash {
                id: flashAnim
                running: false
                from: 1
                to: 0
                duration: 260
            }
        }
    }
}
