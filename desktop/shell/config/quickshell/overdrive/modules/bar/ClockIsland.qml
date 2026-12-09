// The clock as the bar's hero island, with an echo frame overlapping two corners
import QtQuick
import QtQuick.Shapes
import qs.theme

Island {
    id: root

    pad: 16
    spacing: 10

    // echo frame: up-left and down-right, overlapping the frame's corners
    Shape {
        parent: root
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.35)
            strokeWidth: 1
            PathMultiline {
                paths: {
                    const w = root.width, h = root.height;
                    return [
                        [Qt.point(-4.5, h * 0.55), Qt.point(-4.5, 3.5), Qt.point(3.5, -4.5), Qt.point(w * 0.3, -4.5)],
                        [Qt.point(w * 0.7, h + 4.5), Qt.point(w - 3.5, h + 4.5), Qt.point(w + 4.5, h - 3.5), Qt.point(w + 4.5, h * 0.45)]
                    ];
                }
            }
        }
    }
}
