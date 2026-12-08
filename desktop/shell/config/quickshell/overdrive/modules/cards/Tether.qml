// Circuit wires from a card's top edge up to the island it hangs from: three wires, the middle one
// jogging, with pads where they land on the card. Place it at the card's top-left corner.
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

    Shape {
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.55)
            strokeWidth: 1
            PathMultiline {
                paths: {
                    const x = root.at, t = -root.length;
                    return [
                        [Qt.point(x - 6.5, 0), Qt.point(x - 6.5, t)],
                        [Qt.point(x + 0.5, 0), Qt.point(x + 0.5, t / 2 + 2), Qt.point(x + 4.5, t / 2 - 2), Qt.point(x + 4.5, t)],
                        [Qt.point(x + 10.5, 0), Qt.point(x + 10.5, t)]
                    ];
                }
            }
        }
    }
    Repeater {
        model: [-8, -1, 9]
        Rectangle { required property int modelData; x: root.at + modelData; y: -1; width: 3; height: 3; color: root.sign }
    }
}
