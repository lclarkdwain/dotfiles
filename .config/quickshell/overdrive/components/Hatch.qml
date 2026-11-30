// Diagonal stripes rising left to right, `gap` pixels apart, clipped to the item
import QtQuick
import QtQuick.Shapes
import qs.theme

Shape {
    id: hatch

    property color stripe: Theme.accent
    property real gap: 6
    property real lineWidth: 1

    // one segment per stripe, each long enough to cross the whole item before the clip trims it
    readonly property var stripes: {
        const out = [];
        const step = Math.max(2, gap);
        for (let start = -height; start < width; start += step)
            out.push([Qt.point(start, height), Qt.point(start + height, 0)]);
        return out;
    }

    clip: true
    preferredRendererType: Shape.CurveRenderer

    ShapePath {
        fillColor: "transparent"
        strokeColor: hatch.stripe
        strokeWidth: hatch.lineWidth

        PathMultiline { paths: hatch.stripes }
    }
}
