// Reading slot: frame, unit traces along their rings into a bus and junction, pulses per second/minute/hour
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: lens

    required property var auth
    property int second: 0
    property int minute: 0
    property int hour: 0

    readonly property color edge: auth.denied ? Theme.alert : auth.busy ? Theme.accent : Theme.raised
    readonly property color mark: auth.denied ? Theme.alert : Theme.glitch
    readonly property color lit: auth.denied ? Theme.alert : Theme.accent

    // the bus angle (degrees, 0 = right, 90 = down) and the junction's radius
    readonly property real busAt: 30
    readonly property real junctionR: 336
    readonly property Item junctionItem: junction

    function frame(i) {
        const l = 406 + i, r = 494 - i, t = 572 + i, b = 798 - i, c = 10;
        return [Qt.point(l, t + c), Qt.point(l + c, t), Qt.point(r - c, t), Qt.point(r, t + c), Qt.point(r, b - c), Qt.point(r - c, b), Qt.point(l + c, b), Qt.point(l, b - c), Qt.point(l, t + c)];
    }

    function at(r, deg) {
        const a = deg * Math.PI / 180;
        return [450 + r * Math.cos(a), 450 + r * Math.sin(a)];
    }

    // from where the ring crosses the slot's right edge, along the ring to the bus
    function arc(r) {
        const from = Math.atan2(Math.sqrt(r * r - 44 * 44), 44) * 180 / Math.PI;
        const out = [];
        const n = Math.max(2, Math.ceil((from - busAt) / 3));
        for (let i = 0; i <= n; i++)
            out.push(at(r, from + (busAt - from) * i / n));
        return out;
    }

    function pts(list) {
        return list.map(p => Qt.point(p[0], p[1]));
    }

    readonly property var hTrace: arc(190)
    readonly property var mTrace: arc(256)
    readonly property var sTrace: arc(308)
    readonly property var bus: [at(190, busAt), at(junctionR, busAt)]
    readonly property var junctionAt: at(junctionR, busAt)
    readonly property var struts: [[[420, 572], [428, 547]], [[480, 572], [472, 547]]]

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: Qt.alpha(Theme.bg, 0.5)
            strokeColor: lens.edge
            strokeWidth: 1.2
            joinStyle: ShapePath.MiterJoin
            PathPolyline { path: lens.frame(0) }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(lens.edge, 0.45)
            strokeWidth: 1
            joinStyle: ShapePath.MiterJoin
            PathPolyline { path: lens.frame(5) }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(lens.edge, 0.7)
            strokeWidth: 0.8
            PathMultiline { paths: lens.struts.map(t => lens.pts(t)) }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(lens.lit, 0.45)
            strokeWidth: 0.8
            PathMultiline { paths: [lens.pts(lens.hTrace), lens.pts(lens.mTrace), lens.pts(lens.bus)] }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(lens.mark, 0.55)
            strokeWidth: 0.8
            PathPolyline { path: lens.pts(lens.sTrace) }
        }
    }

    // where each trace joins the bus
    Repeater {
        model: [lens.at(190, lens.busAt), lens.at(256, lens.busAt), lens.at(308, lens.busAt)]
        Rectangle {
            required property var modelData
            x: modelData[0] - 1.5
            y: modelData[1] - 1.5
            width: 3
            height: 3
            color: Qt.alpha(lens.lit, 0.6)
        }
    }

    // the junction: a small diamond that flashes and throws a ring when a pulse arrives
    Item {
        id: junction
        x: lens.junctionAt[0]
        y: lens.junctionAt[1]

        property real flash: 0
        property real size: 7

        function hit(tint, size) {
            burst.border.color = tint;
            boom.stop();
            burstGrow.to = size;
            burstGrowH.to = size;
            boom.start();
        }

        Rectangle {
            anchors.centerIn: parent
            width: 7
            height: 7
            rotation: 45
            color: Qt.alpha(lens.lit, 0.25 + 0.75 * junction.flash)
            border.color: lens.lit
            border.width: 1
        }

        Rectangle {
            id: burst
            anchors.centerIn: parent
            width: 7
            height: 7
            rotation: 45
            color: "transparent"
            border.width: 1
            opacity: 0
        }

        ParallelAnimation {
            id: boom
            NumberAnimation { id: burstGrow; target: burst; property: "width"; from: 7; to: 28; duration: 420; easing.type: Easing.OutCubic }
            NumberAnimation { id: burstGrowH; target: burst; property: "height"; from: 7; to: 28; duration: 420; easing.type: Easing.OutCubic }
            NumberAnimation { target: burst; property: "opacity"; from: 0.9; to: 0; duration: 420 }
            NumberAnimation { target: junction; property: "flash"; from: 1; to: 0; duration: 500 }
        }
    }

    // one rider per unit: along its trace, then up the bus into the junction
    component Rider: Item {
        id: rider

        required property Item host
        required property var trace
        property color tint: host.lit
        property real burst: 24

        anchors.fill: parent

        function go() {
            ride.restart();
        }

        Rectangle {
            id: dot
            width: 3
            height: 3
            color: rider.tint
            opacity: 0
            x: walk.x - 1.5
            y: walk.y - 1.5
        }

        PathInterpolator {
            id: walk
            path: Path {
                startX: rider.trace[0][0]
                startY: rider.trace[0][1]
                PathPolyline { path: rider.host.pts(rider.trace.concat([rider.host.junctionAt])) }
            }
        }

        SequentialAnimation {
            id: ride
            ParallelAnimation {
                NumberAnimation { target: walk; property: "progress"; from: 0; to: 1; duration: 700; easing.type: Easing.InOutSine }
                SequentialAnimation {
                    NumberAnimation { target: dot; property: "opacity"; from: 0; to: 1; duration: 80 }
                    PauseAnimation { duration: 560 }
                    NumberAnimation { target: dot; property: "opacity"; to: 0; duration: 60 }
                }
            }
            ScriptAction { script: rider.host.junctionItem.hit(rider.tint, rider.burst) }
        }
    }

    Rider { id: sRider; host: lens; trace: lens.sTrace; tint: lens.mark; burst: 20 }
    Rider { id: mRider; host: lens; trace: lens.mTrace; burst: 34 }
    Rider { id: hRider; host: lens; trace: lens.hTrace; burst: 48 }

    onSecondChanged: sRider.go()
    onMinuteChanged: mRider.go()
    onHourChanged: hRider.go()
}
