// Circuit wires from a card's top edge up to the island it hangs from: three wires, the middle one
// jogging, with pads where they land on the card. Place it at the card's top-left corner. Only a pinned
// card is wired: pinning draws the wires down from the island, unpinning pulls them back up.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    // the island's centre, in the card's x
    property real at: 40
    // how far above the card the island's bottom edge sits
    property real length: 12
    property color sign: Theme.accent
    property bool anchored: true
    // 0..1 as the wires reach down from the island to the card
    property real grow: anchored ? 1 : 0
    Behavior on grow { NumberAnimation { duration: 260; easing.type: Easing.OutCubic } }

    Shape {
        visible: root.grow > 0
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.55)
            strokeWidth: 1
            PathMultiline {
                paths: {
                    const x = root.at, t = -root.length;
                    // the wires' lower ends, drawn from the island at t toward the card at 0
                    const y = v => t + (v - t) * root.grow;
                    return [
                        [Qt.point(x - 6.5, y(0)), Qt.point(x - 6.5, t)],
                        [Qt.point(x + 0.5, y(0)), Qt.point(x + 0.5, y(t / 2 + 2)), Qt.point(x + 4.5, y(t / 2 - 2)), Qt.point(x + 4.5, t)],
                        [Qt.point(x + 10.5, y(0)), Qt.point(x + 10.5, t)]
                    ];
                }
            }
        }
    }
    Repeater {
        model: [-8, -1, 9]
        Rectangle { required property int modelData; visible: root.grow >= 1; x: root.at + modelData; y: -1; width: 3; height: 3; color: root.sign }
    }
}
