// The chronometer at Today's centre, a HUD reticle in three depths: faint blurred arcs at the back, broken
// arcs, dividers and wedge panels turning in the middle, and the time bright in front. The hour is 12 ring
// segments (past ones bold, the current one filling with the minutes) with a lit wedge on the current hour
// and its number large in the middle; the minute a coral arc filling inside 60 dashes, which light up
// second by second.
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    required property date now
    // [{ index, code, label, hours (0-24, fractional), shift (days from ours) }] marked on the hour ring
    property var zones: []
    property int hoverZone: -1
    property color sign: Theme.accent

    readonly property real r: width / 2
    readonly property int hour12: now.getHours() % 12
    readonly property real minuteFrac: (now.getMinutes() + now.getSeconds() / 60) / 60
    readonly property bool reacting: Media.playing && Media.levels.length > 0

    // the day on a 24-hour scale, and today's daylight from the forecast ("HH:mm", the place's own time)
    readonly property real dayFrac: (now.getHours() * 60 + now.getMinutes()) / 1440
    readonly property real riseFrac: dayMinutes(Weather.daily.length ? Weather.daily[0].sunrise : "") / 1440
    readonly property real setFrac: dayMinutes(Weather.daily.length ? Weather.daily[0].sunset : "") / 1440
    readonly property bool hasSun: riseFrac >= 0 && setFrac > riseFrac
    function dayMinutes(hhmm) {
        return hhmm ? Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5)) : -1440;
    }

    // zones within a quarter hour share one tag
    readonly property var tags: {
        const out = [];
        for (const z of zones) {
            const near = out.find(t => Math.abs(t.hours - z.hours) < 0.25);
            if (near) {
                near.codes.push(z.code);
                near.labels.push(z.label);
                near.indexes.push(z.index);
                near.other = near.other && z.shift !== 0;
            } else {
                out.push({ hours: z.hours, codes: [z.code], labels: [z.label], indexes: [z.index], other: z.shift !== 0, shift: z.shift, time: String(Math.floor(Math.round(z.hours * 60) / 60) % 24).padStart(2, "0") + ":" + String(Math.round(z.hours * 60) % 60).padStart(2, "0") });
            }
        }
        return out;
    }

    // points along an arc at radius k of r, from degree a to b (0 at 12, clockwise)
    function arc(k, a, b) {
        const pts = [], n = Math.max(2, Math.ceil(Math.abs(b - a) / 3));
        for (let i = 0; i <= n; i++) {
            const t = (a + (b - a) * i / n - 90) * Math.PI / 180;
            pts.push(Qt.point(root.r + Math.cos(t) * root.r * k, root.r + Math.sin(t) * root.r * k));
        }
        return pts;
    }
    function at(f, k) {
        const t = f * 2 * Math.PI - Math.PI / 2;
        return Qt.point(root.r + Math.cos(t) * root.r * k, root.r + Math.sin(t) * root.r * k);
    }

    // the waveform glows under the reticle while something plays
    RadialVisualiser {
        anchors.fill: parent
        base: root.r * 0.1
        reach: root.r * 0.62
        opacity: root.reacting ? 0.6 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Tokens.dur(300) } }
    }

    // a closed annular wedge between radii k1 and k2, from degree a to b
    function wedge(k1, k2, a, b) {
        const out = arc(k1, a, b).concat(arc(k2, b, a));
        out.push(out[0]);
        return out;
    }

    // ---- back: wide faint arcs, out of focus behind the glass
    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        opacity: 0.35
        layer.enabled: true
        layer.effect: MultiEffect {
            blurEnabled: true
            blur: 0.5
            blurMax: 24
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: root.sign
            strokeWidth: 10
            capStyle: ShapePath.FlatCap
            // clear of the daylight ring, which they would blur
            PathMultiline { paths: [root.arc(0.65, 200, 290), root.arc(0.65, 20, 70), root.arc(0.5, 110, 170)] }
        }
        RotationAnimation on rotation { running: root.visible; loops: Animation.Infinite; from: 0; to: 360; duration: Tokens.dur(160000) }
    }

    // ---- middle: broken arcs, radial dividers and outlined wedge panels, turning slowly both ways
    // each turning shape glows in its own layer: turning then only rotates the texture, it never redraws
    Item {
        anchors.fill: parent
        opacity: 0.6

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            layer.enabled: true
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: root.sign
                shadowOpacity: 0.6
                shadowBlur: 0.4
                shadowHorizontalOffset: 0
                shadowVerticalOffset: 0
                blurMax: 12
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                PathMultiline { paths: [root.arc(1.0, -70, 30), root.arc(1.0, 60, 150), root.arc(1.0, 175, 260), root.arc(0.97, 280, 330)] }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 4
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.97, 36, 54), root.arc(1.0, 268, 276)] }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 4
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.97, 154, 168)] }
            }
            // the reference's panels: outlined wedges with a faint fill
            ShapePath {
                fillColor: Qt.alpha(root.sign, 0.06)
                strokeColor: root.sign
                strokeWidth: 1
                PathPolyline { path: root.wedge(0.47, 0.62, 48, 78) }
            }
            ShapePath {
                fillColor: Qt.alpha(root.sign, 0.06)
                strokeColor: root.sign
                strokeWidth: 1
                PathPolyline { path: root.wedge(0.5, 0.76, 212, 236) }
            }
            RotationAnimation on rotation { running: root.visible; loops: Animation.Infinite; from: 0; to: 360; duration: Tokens.dur(120000) }
        }
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            layer.enabled: true
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: root.sign
                shadowOpacity: 0.6
                shadowBlur: 0.4
                shadowHorizontalOffset: 0
                shadowVerticalOffset: 0
                blurMax: 12
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                // dividers from the inner rings out past the hour ring
                PathMultiline { paths: [45, 135, 225, 315].map(a => [root.at(a / 360, 0.4), root.at(a / 360, 0.95)]) }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                PathMultiline { paths: [root.arc(0.79, 0, 140), root.arc(0.79, 160, 330), root.arc(0.52, 20, 120), root.arc(0.52, 150, 300)] }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 3
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.79, 140, 146), root.arc(0.79, 150, 154), root.arc(0.52, 300, 306)] }
            }
            RotationAnimation on rotation { running: root.visible; loops: Animation.Infinite; from: 360; to: 0; duration: Tokens.dur(90000) }
        }
    }

    // ---- outermost: the day in 24 hours, the daylight in soft white, now marked with a coral sun
    Item {
        anchors.fill: parent
        layer.enabled: true
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: Theme.bright
            // a faint halo only: more blurs the thin band
            shadowOpacity: 0.3
            shadowBlur: 0.15
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 12
        }
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(root.sign, 0.3)
                strokeWidth: 1
                PathPolyline { path: root.arc(0.925, 0, 360) }
            }
            // the daylight still to come, then the part already passed, brighter
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.hasSun ? Qt.alpha(Theme.bright, 0.3) : "transparent"
                strokeWidth: 4
                capStyle: ShapePath.FlatCap
                PathPolyline { path: root.arc(0.925, root.riseFrac * 360, Math.max(root.riseFrac, root.setFrac) * 360) }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.hasSun && root.dayFrac > root.riseFrac ? Theme.bright : "transparent"
                strokeWidth: 4
                capStyle: ShapePath.FlatCap
                PathPolyline { path: root.arc(0.925, root.riseFrac * 360, Math.max(root.riseFrac, Math.min(root.dayFrac, root.setFrac)) * 360 + 0.01) }
            }
        }
        // sunrise and sunset ticks
        Repeater {
            model: root.hasSun ? [root.riseFrac, root.setFrac] : []
            Item {
                required property real modelData
                anchors.centerIn: parent
                width: 2
                height: root.width
                rotation: modelData * 360
                Rectangle { y: root.r * 0.075 - 6; width: 1.5; height: 12; color: Theme.bright }
            }
        }
        // now: the sun, a ring with a dot
        Rectangle {
            readonly property point p: root.at(root.dayFrac, 0.925)
            x: p.x - width / 2
            y: p.y - height / 2
            width: 11
            height: 11
            radius: 6
            color: Theme.bg
            border.color: Theme.glitch
            border.width: 1.5
            Rectangle { anchors.centerIn: parent; width: 4; height: 4; radius: 2; color: Theme.glitch }
        }
    }

    // ---- front: the time, bright
    Item {
        id: reticle
        anchors.fill: parent
        layer.enabled: true
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: root.sign
            shadowOpacity: 0.9
            shadowBlur: 0.55
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 18
        }

        // the current hour's wedge, from the inner rings out to the hour ring
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: Qt.alpha(root.sign, 0.12)
                strokeColor: Qt.alpha(root.sign, 0.8)
                strokeWidth: 1
                PathPolyline { path: root.wedge(0.36, 0.91, root.hour12 * 30, root.hour12 * 30 + 30) }
            }
        }

        // the hour ring: 12 segments, past ones bold, the current one filling, the rest thin
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(root.sign, 0.45)
                strokeWidth: 1
                PathMultiline { paths: Array.from({ length: 12 }, (_, i) => root.arc(0.86, i * 30 + 2, i * 30 + 28)) }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 9
                capStyle: ShapePath.FlatCap
                PathMultiline {
                    paths: Array.from({ length: root.hour12 }, (_, i) => root.arc(0.86, i * 30 + 2, i * 30 + 28))
                        .concat([root.arc(0.86, root.hour12 * 30 + 2, root.hour12 * 30 + 2 + 26 * root.minuteFrac)])
                }
            }
        }

        // 60 dashes, every fifth longer: each second the next lights up, the minute's block rides them
        Repeater {
            model: 60
            Item {
                id: dash
                required property int index
                readonly property bool ticked: index <= root.now.getSeconds()
                anchors.centerIn: parent
                width: 2
                height: root.width
                rotation: index * 6
                Rectangle {
                    y: root.r - root.r * 0.72
                    width: dash.ticked ? 2.5 : 1.5
                    height: dash.index % 5 === 0 ? root.r * 0.07 : root.r * 0.04
                    color: dash.ticked ? Theme.accentHi : Qt.alpha(root.sign, dash.index % 5 === 0 ? 0.5 : 0.22)
                }
            }
        }
        // the minute: a coral arc filling from 12 inside the dashes, a head tick across them
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(Theme.glitch, 0.18)
                strokeWidth: 5
                capStyle: ShapePath.FlatCap
                PathPolyline { path: root.arc(0.62, 0, 360) }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: Theme.glitch
                strokeWidth: 5
                capStyle: ShapePath.FlatCap
                PathPolyline { path: root.arc(0.62, 0, root.minuteFrac * 360 + 0.01) }
            }
        }
        Item {
            anchors.fill: parent
            rotation: root.minuteFrac * 360
            Rectangle { x: root.r - 1; y: root.r - root.r * 0.74; width: 2; height: root.r * 0.15; color: Theme.glitch }
        }

        // a thin track inside the dashes
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(root.sign, 0.4)
                strokeWidth: 1
                PathMultiline { paths: [root.arc(0.44, 0, 360)] }
            }
        }
    }

    // the ring holding the hour: four quarters of the hour, each lighting as it starts
    Repeater {
        model: 4
        Shape {
            id: quarter
            required property int index
            readonly property int now: Math.floor(root.now.getMinutes() / 15)
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            // its own layer, so the breath only fades a finished texture
            opacity: index === now ? pulse.value : 1
            layer.enabled: true
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: root.sign
                shadowOpacity: 0.9
                shadowBlur: 0.55
                shadowHorizontalOffset: 0
                shadowVerticalOffset: 0
                blurMax: 18
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: quarter.index <= quarter.now ? root.sign : Qt.alpha(root.sign, 0.3)
                strokeWidth: quarter.index <= quarter.now ? 3 : 2
                capStyle: ShapePath.FlatCap
                PathPolyline { path: root.arc(0.32, quarter.index * 90 + 8, quarter.index * 90 + 82) }
            }
        }
    }

    QtObject {
        id: pulse
        property real value: 1
    }
    SequentialAnimation {
        running: root.visible
        loops: Animation.Infinite
        NumberAnimation { target: pulse; property: "value"; from: 1; to: 0.4; duration: 1200; easing.type: Easing.InOutSine }
        NumberAnimation { target: pulse; property: "value"; from: 0.4; to: 1; duration: 1200; easing.type: Easing.InOutSine }
    }

    // the hour, in the middle ring
    Row {
        anchors.centerIn: parent
        spacing: Tokens.s1
        layer.enabled: true
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: root.sign
            shadowOpacity: 0.9
            shadowBlur: 0.6
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 16
        }
        Txt {
            id: hourText
            role: "display"
            font.pixelSize: Tokens.px(56)
            color: Theme.bright
            text: Qt.formatTime(root.now, Config.clock.twelveHour ? "h" : "HH")
        }
        Txt {
            anchors.baseline: hourText.baseline
            role: "label"
            color: root.sign
            text: Config.clock.twelveHour ? Qt.formatTime(root.now, "AP") : "H"
        }
    }

    // the minute number, at the arc's head
    Tag {
        // inside the marker's line, clear of the frame
        readonly property point p: root.at(root.minuteFrac, 0.5)
        x: p.x - width / 2
        y: p.y - height / 2
        sign: Theme.glitch
        Txt { anchors.verticalCenter: parent.verticalCenter; role: "value"; color: Theme.bright; text: Qt.formatTime(root.now, "mm") }
        Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: Theme.glitch; text: "M" }
    }


    // other zones: a mark on the hour ring at their hour, and a tag in the empty corner of the dial's square for its
    // quadrant, joined by a drafting leader: straight up or down, one 45° run, then level into the tag. The tag holds its corner as the mark creeps; when the
    // zone moves to another corner the leader and tag draw on again there. Same tag as World Time.
    Repeater {
        // by count, so the minute's new hours do not rebuild the tags and replay their draw-on
        model: root.tags.length
        Item {
            id: zone
            required property int index
            readonly property var t: root.tags[index] ?? { hours: 0, codes: [], indexes: [], other: false, times: [] }
            readonly property real a: (t.hours % 12) / 12 * 2 * Math.PI - Math.PI / 2
            readonly property real mx: root.r + Math.cos(a) * root.r * 0.86
            readonly property real my: root.r + Math.sin(a) * root.r * 0.86
            readonly property bool onRight: mx >= root.r
            readonly property bool onTop: my < root.r
            // tags sharing a corner stack outward from it in the order of their marks, the mark nearest the
            // corner's edge first, so the leaders nest and never cross
            readonly property int slot: root.tags.filter((o, i) => {
                const oa = (o.hours % 12) / 12 * 2 * Math.PI - Math.PI / 2;
                if ((Math.cos(oa) >= 0) !== onRight || (Math.sin(oa) < 0) !== onTop || i === index)
                    return false;
                const edge = onTop ? Math.sin(a) - Math.sin(oa) : Math.sin(oa) - Math.sin(a);
                return edge > 1e-6 || (Math.abs(edge) <= 1e-6 && i < index);
            }).length
            readonly property string place: (onTop ? "t" : "b") + (onRight ? "r" : "l") + slot
            readonly property bool lit: t.indexes.includes(root.hoverZone)
            // white ink stands out from the dial's cyan; coral on another day
            readonly property color tone: t.other ? Theme.glitch : Theme.bright

            readonly property real tx: onRight ? root.width + Tokens.px(16) - plate.width : -Tokens.px(16)
            readonly property real ty: onTop ? Tokens.px(2) + slot * Tokens.px(40) : root.height - Tokens.px(2) - plate.height - slot * Tokens.px(40)
            // the leader: vertical from the mark, a 45° run as long as the room allows, then level into the tag,
            // with at least a short level run. A mark already over the tag takes a 45° run in towards the box,
            // then drops onto its edge away from the caption.
            readonly property real dir: onRight ? 1 : -1
            readonly property real nearX: onRight ? tx : tx + plate.width
            readonly property bool above: (nearX - mx) * dir < Tokens.px(10)
            readonly property real ey: above ? ty + plate.plateTop + (onTop ? plate.plateHeight : 0) : ty + plate.joinY
            readonly property real fall: Math.abs(ey - my)
            readonly property real down: Math.sign(ey - my)
            // where it lands on the box's edge when it drops: under the mark, kept a little in from the corners
            readonly property real landX: Math.max(tx + Tokens.px(14), Math.min(tx + plate.width - Tokens.px(14), mx))
            readonly property real diag: above ? Math.min(fall, Math.abs(landX - mx)) : Math.max(0, Math.min(fall, (nearX - mx) * dir - Tokens.px(10)))
            // the corners: p1 ends the first run, p2 the second, p3 is where it meets the tag
            readonly property real p1x: above ? mx + Math.sign(landX - mx) * diag : mx
            readonly property real p1y: above ? my + down * diag : my + down * (fall - diag)
            readonly property real p2x: above ? p1x : mx + dir * diag
            readonly property real p2y: ey
            readonly property real p3x: above ? p1x : nearX

            // draw-on: the three runs in turn, then the tag flickers in
            property real k: 0
            readonly property real k0: Math.min(1, k * 3)
            readonly property real k1: Math.max(0, Math.min(1, k * 3 - 1))
            readonly property real k2: Math.max(0, k * 3 - 2)
            anchors.fill: parent
            z: 3
            onPlaceChanged: redraw.restart()
            Component.onCompleted: redraw.start()

            SequentialAnimation {
                id: redraw
                PropertyAction { target: zone; property: "k"; value: 0 }
                PropertyAction { target: plate; property: "opacity"; value: 0 }
                NumberAnimation { target: zone; property: "k"; to: 1; duration: Tokens.dur(420); easing.type: Easing.OutCubic }
                NumberAnimation { target: plate; property: "opacity"; to: 0.6; duration: 40 }
                NumberAnimation { target: plate; property: "opacity"; to: 0.1; duration: 50 }
                NumberAnimation { target: plate; property: "opacity"; to: 1; duration: 80 }
            }

            Rectangle {
                x: zone.mx - 3
                y: zone.my - 3
                width: 6
                height: 6
                rotation: 45
                color: zone.tone
            }
            Shape {
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    fillColor: "transparent"
                    strokeColor: Qt.alpha(zone.tone, 0.75)
                    strokeWidth: 1
                    PathMove { x: zone.mx; y: zone.my }
                    PathLine { x: zone.mx + (zone.p1x - zone.mx) * zone.k0; y: zone.my + (zone.p1y - zone.my) * zone.k0 }
                    PathLine { x: zone.p1x + (zone.p2x - zone.p1x) * zone.k1; y: zone.p1y + (zone.p2y - zone.p1y) * zone.k1 }
                    PathLine { x: zone.p2x + (zone.p3x - zone.p2x) * zone.k2; y: zone.p2y }
                }
            }

            // the code, the time there, and the day when it is not ours
            Tag {
                id: plate
                x: zone.tx
                y: zone.ty
                opacity: 0
                sign: zone.tone
                lit: zone.lit
                kickerRight: !zone.onRight
                // a word, not "-1D": D reads as 0 in this face
                kicker: (zone.t.labels ?? []).join(" / ") + (zone.t.other ? (zone.t.shift > 0 ? " · TOMORROW" : " · YESTERDAY") : "")
                // the caption away from the leader: the slant reaches bottom tags from above
                kickerBelow: !zone.onTop
                Txt { anchors.verticalCenter: parent.verticalCenter; role: "value"; color: Theme.bright; text: zone.t.time ?? "" }
            }
        }
    }

}
