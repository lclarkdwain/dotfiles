// The long link between two groups of islands, in layers that cross: a main wire jogging up off the lane,
// a second jogging at other points, a dashed one beneath. Decoration; the Spine carries the lights.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    property real x0: 0
    property real x1: 100
    property real y0: 26
    property color sign: Theme.accent

    readonly property real lo: Math.min(x0, x1)
    readonly property real hi: Math.max(x0, x1)
    readonly property real span: hi - lo

    Shape {
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.34)
            strokeWidth: 1
            PathPolyline { path: [Qt.point(root.lo, root.y0 + 0.5), Qt.point(root.lo + 14, root.y0 + 0.5), Qt.point(root.lo + 20, root.y0 - 5.5), Qt.point(root.hi - 20, root.y0 - 5.5), Qt.point(root.hi - 14, root.y0 + 0.5), Qt.point(root.hi, root.y0 + 0.5)] }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.2)
            strokeWidth: 1
            PathPolyline { path: [Qt.point(root.lo, root.y0 + 3.5), Qt.point(root.lo + root.span * 0.22, root.y0 + 3.5), Qt.point(root.lo + root.span * 0.22 + 12, root.y0 - 8.5), Qt.point(root.hi - root.span * 0.3 - 12, root.y0 - 8.5), Qt.point(root.hi - root.span * 0.3, root.y0 + 3.5), Qt.point(root.hi, root.y0 + 3.5)] }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.18)
            strokeWidth: 1
            strokeStyle: ShapePath.DashLine
            dashPattern: [2, 4]
            PathPolyline { path: [Qt.point(root.lo + 6, root.y0 + 6.5), Qt.point(root.hi - 6, root.y0 + 6.5)] }
        }
    }

    Repeater {
        model: [[root.lo - 1, root.y0 - 1], [root.hi - 2, root.y0 - 1], [root.lo - 1, root.y0 + 2], [root.hi - 2, root.y0 + 2]]
        Rectangle { required property var modelData; x: modelData[0]; y: modelData[1]; width: 3; height: 2; color: Qt.alpha(root.sign, 0.7) }
    }
}
