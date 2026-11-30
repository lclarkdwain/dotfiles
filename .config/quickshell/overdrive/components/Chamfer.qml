// The overdrive plate outline: a rectangle with its top-right and bottom-left corners cut at 45°.
// Size it like any item; a cut of 0 leaves that corner square, and a notch steps the lower left edge in.
import QtQuick
import QtQuick.Shapes
import qs.theme

Shape {
    id: shape

    property real topRight: 12
    property real bottomLeft: 0
    property real notch: 0
    property color fill: Theme.plate
    property color stroke: Theme.line
    property real strokeWidth: 1

    // corners clockwise from the top-left, skipping a cut corner's point for the two ends of its bevel
    readonly property var outline: {
        const w = width, h = height, tr = Math.min(topRight, w, h);
        if (notch > 0) {
            const n = Math.min(notch, w), low = Math.min(h * 0.4, 18), high = Math.min(h * 0.55, low + 6);
            return [Qt.point(0, 0), Qt.point(w - tr, 0), Qt.point(w, tr), Qt.point(w, h), Qt.point(n, h), Qt.point(n, h - low), Qt.point(0, h - high), Qt.point(0, 0)];
        }
        const bl = Math.min(bottomLeft, w, h);
        return [Qt.point(0, 0), Qt.point(w - tr, 0), Qt.point(w, tr), Qt.point(w, h), Qt.point(bl, h), Qt.point(0, h - bl), Qt.point(0, 0)];
    }

    preferredRendererType: Shape.CurveRenderer

    ShapePath {
        fillColor: shape.fill
        strokeColor: shape.stroke
        strokeWidth: shape.strokeWidth

        PathPolyline { path: shape.outline }
    }
}
