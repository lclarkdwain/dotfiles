// Separator: a short slash run in the accent, then a hairline: ///----------
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    property color sign: Theme.accent
    property int strokes: 4

    readonly property var slashes: {
        const out = [];
        for (let i = 0; i < strokes; i++)
            out.push([Qt.point(i * 5, height - 0.5), Qt.point(i * 5 + 3.5, 0.5)]);
        return out;
    }

    implicitHeight: 7

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.sign
            strokeWidth: 1.4
            PathMultiline { paths: root.slashes }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Theme.line
            strokeWidth: 1
            PathPolyline { path: [Qt.point(root.strokes * 5 + 4, root.height / 2), Qt.point(Math.max(root.strokes * 5 + 4, root.width), root.height / 2)] }
        }
    }
}
