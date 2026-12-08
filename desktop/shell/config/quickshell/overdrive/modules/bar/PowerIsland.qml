// Power: a small square island with an echo frame on two corners, like the clock's
import QtQuick
import QtQuick.Shapes
import qs.theme

Island {
    id: root

    sign: Theme.alert
    marker: Theme.alert
    pad: 11

    Shape {
        parent: root
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.4)
            strokeWidth: 1
            PathMultiline {
                paths: {
                    const w = root.width, h = root.height;
                    return [
                        [Qt.point(-4.5, h * 0.6), Qt.point(-4.5, -4.5), Qt.point(w * 0.5, -4.5)],
                        [Qt.point(w * 0.5, h + 4.5), Qt.point(w + 4.5, h + 4.5), Qt.point(w + 4.5, h * 0.4)]
                    ];
                }
            }
        }
    }

    Text {
        text: "⏻"
        color: root.lit ? Theme.bright : Theme.alert
        font.family: Theme.icon
        font.pixelSize: 16
        anchors.verticalCenter: parent.verticalCenter
    }
}
