// A run of islands; the Spine connects them, and a faint dashed lane runs under each gap
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: bus

    default property alias content: row.data
    property real spacing: 18
    property color sign: Theme.accent
    // the lower lane, where the long links from other groups join
    readonly property real laneY: 32 / 2 + 10

    readonly property Item items: row

    implicitWidth: row.implicitWidth
    implicitHeight: 32

    // [{ x0, x1 }] for each gap between visible islands
    readonly property var gaps: {
        const kids = [];
        for (let i = 0; i < row.children.length; i++) {
            const k = row.children[i];
            if (k.visible && k.width > 0)
                kids.push({ x: k.x, w: k.width });
        }
        const out = [];
        for (let i = 1; i < kids.length; i++)
            out.push({ x0: kids[i - 1].x + kids[i - 1].w, x1: kids[i].x });
        return out;
    }

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(bus.sign, 0.22)
            strokeWidth: 1
            strokeStyle: ShapePath.DashLine
            dashPattern: [3, 3]
            PathMultiline { paths: bus.gaps.map(g => [Qt.point(g.x0 - 4, bus.laneY + 0.5), Qt.point(g.x1 + 4, bus.laneY + 0.5)]) }
        }
    }

    Row {
        id: row
        spacing: bus.spacing
    }
}
