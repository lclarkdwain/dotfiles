// The lock's clock: numbered rings turn the time into a window at three o'clock; the left half is a sun and moon sky
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    required property var auth
    required property date now
    // tear strength, 0..1; kick() sets it and it settles back to 0
    property real jolt: 0
    // the unlock: each ring's turn in degrees, seconds, minutes, hours; and its breakdown into atoms, 0..1, with
    // the window, date and disc last
    property var turns: [0, 0, 0]
    property var dust: [0, 0, 0]
    property real coreDust: 0
    // the beat between the vault clicking home and its breakdown: the window glows and ACCESS GRANTED decodes
    property real flare: 0

    readonly property real c: width / 2
    readonly property real u: width / 640
    readonly property bool twelve: Config.clock.twelveHour
    readonly property color hot: auth.granted ? auth.success : auth.denied ? Theme.alert : auth.busy ? Theme.sign.power : Theme.accent
    readonly property bool whirling: auth.busy || auth.granted

    function pad(n) {
        return String(n).padStart(2, "0");
    }
    // monotonic counts, so the rings never turn backwards at the wrap
    function totals(d) {
        const day = Math.floor((d.getTime() - d.getTimezoneOffset() * 60000) / 86400000) - 20000;
        const h = day * 24 + d.getHours(), m = h * 60 + d.getMinutes();
        return { h, m, s: m * 60 + d.getSeconds() };
    }
    readonly property var base: totals(new Date())
    readonly property var tot: totals(now)

    function kick(strength: real) {
        joltAnim.stop();
        jolt = strength;
        joltAnim.start();
        nudge.restart();
    }
    NumberAnimation {
        id: joltAnim
        target: root
        property: "jolt"
        to: 0
        duration: 260
        easing.type: Easing.OutCubic
    }
    // set, not bound: Glitch resets its progress when it loads
    onJoltChanged: tear.progress = jolt

    transform: Translate { id: shift }
    SequentialAnimation {
        id: nudge
        NumberAnimation { target: shift; property: "x"; to: root.auth.hits % 2 ? -4 : 4; duration: 45 }
        NumberAnimation { target: shift; property: "x"; to: root.auth.hits % 2 ? 3 : -3; duration: 45 }
        NumberAnimation { target: shift; property: "x"; to: 0; duration: 60 }
    }

    Glitch {
        id: tear
        anchors.fill: parent
        shown: true
        frozen: root.jolt > 0.001

        // the disc behind the rings: its fill fades, its rim breaks down with the core
        Rectangle {
            anchors.centerIn: parent
            width: 2 * 300 * root.u
            height: width
            radius: width / 2
            color: Qt.alpha(Theme.bg, 0.5)
            opacity: 1 - root.coreDust
        }
        Atomize {
            anchors.fill: parent
            progress: root.coreDust
            tint: root.hot
            Rectangle {
                anchors.centerIn: parent
                width: 2 * 300 * root.u
                height: width
                radius: width / 2
                color: "transparent"
                border.color: Qt.alpha(Theme.accent, 0.22)
                border.width: 1
            }
        }

        Tumbler { slot: 2; key: "h"; count: root.twelve ? 12 : 24; radius: 116; tick: 146; every: 1; big: 58; small: 14 }
        Tumbler { slot: 1; key: "m"; count: 60; radius: 196; tick: 226; every: 5; big: 42; small: 12 }
        Tumbler { slot: 0; key: "s"; count: 60; radius: 262; tick: 286; every: 5; big: 26; small: 11; smooth: true }

        // the window and the date go last
        Atomize {
            anchors.fill: parent
            progress: root.coreDust
            tint: root.hot

            // the sky, on the left half: an arc from sunrise at six o'clock to sunset at twelve
            Item {
                id: sky
                anchors.fill: parent
                readonly property real rad: 240 * root.u
                readonly property string rise: Weather.daily.length ? Weather.daily[0].sunrise : ""
                readonly property string set: Weather.daily.length ? Weather.daily[0].sunset : ""
                function mins(hm) {
                    const p = String(hm).split(":");
                    return Number(p[0]) * 60 + Number(p[1]);
                }
                readonly property real nowMin: root.now.getHours() * 60 + root.now.getMinutes() + root.now.getSeconds() / 60
                readonly property real up: rise === "" ? 360 : mins(rise)
                readonly property real down: set === "" ? 1080 : mins(set)
                readonly property bool day: nowMin >= up && nowMin < down
                // how far along the arc: the day from sunrise to sunset, or the night from sunset to sunrise
                readonly property real f: day ? (nowMin - up) / (down - up) : ((nowMin - down + 1440) % 1440) / (1440 - (down - up))
                // the moon's age in the 29.53-day cycle, 0 new, 0.5 full, from a known new moon
                // rounded so the moon repaints a few times a day, not every second
                readonly property real phase: Math.round((((root.now.getTime() - Date.UTC(2000, 0, 6, 18, 14)) / 86400000 / 29.530588853) % 1 + 1) % 1 * 200) / 200
                // a top-based clockwise angle to a point on the arc
                function at(deg, rr) {
                    const t = (deg - 90) * Math.PI / 180;
                    return Qt.point(root.c + Math.cos(t) * rr, root.c + Math.sin(t) * rr);
                }
                readonly property point body: at(180 + 180 * f, rad)

                // the arc, faint, and the part already travelled brighter
                Shape {
                    anchors.fill: parent
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(root.hot, 0.22)
                        strokeWidth: 1
                        strokeStyle: ShapePath.DashLine
                        dashPattern: [2, 4]
                        PathAngleArc { centerX: root.c; centerY: root.c; radiusX: sky.rad; radiusY: sky.rad; startAngle: 90; sweepAngle: 180 }
                    }
                    ShapePath {
                        fillColor: "transparent"
                        // warm by day, moonlight by night
                        strokeColor: sky.day ? Qt.alpha(Theme.glitch, 0.7) : Qt.alpha(Theme.fg, 0.6)
                        strokeWidth: 1.5
                        PathAngleArc { centerX: root.c; centerY: root.c; radiusX: sky.rad; radiusY: sky.rad; startAngle: 90; sweepAngle: 180 * sky.f }
                    }
                }
                // the horizon at each end, with the times
                Repeater {
                    // each end: its angle, and whether it is the sunrise; by day the sun rises at the bottom,
                    // by night the moon's path starts at sunset there
                    model: [[180, sky.day], [360, !sky.day]]
                    Item {
                        id: end
                        required property var modelData
                        readonly property point p: sky.at(modelData[0], sky.rad)
                        // sunrise amber, sunset coral
                        readonly property color tone: modelData[1] ? Theme.warn : Theme.glitch
                        Rectangle { x: end.p.x - 9; y: end.p.y; width: 18; height: 1; color: Qt.alpha(end.tone, 0.7) }
                        // past the arc's end, above the top or below the bottom, clear of the body's tag
                        Row {
                            x: end.p.x - width / 2
                            y: end.modelData[0] === 360 ? end.p.y - height - 4 : end.p.y + 4
                            visible: sky.rise !== ""
                            spacing: 5
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: end.modelData[1] ? "󰖜" : "󰖛"
                                color: end.tone
                                font.family: Theme.icon
                                font.pixelSize: Math.round(14 * root.u)
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: end.modelData[1] ? sky.rise : sky.set
                                color: Qt.alpha(end.tone, 0.85)
                                font.family: Theme.mono
                                font.pixelSize: Math.round(10 * root.u)
                                font.letterSpacing: 2
                            }
                        }
                    }
                }

                // the sun: a coral disc in a thin ring
                Item {
                    visible: sky.day
                    x: sky.body.x
                    y: sky.body.y
                    scale: root.u
                    transformOrigin: Item.TopLeft
                    Rectangle { x: -13; y: -13; width: 26; height: 26; radius: 13; color: "transparent"; border.color: Qt.alpha(Theme.glitch, 0.4); border.width: 1 }
                    Rectangle { x: -7; y: -7; width: 14; height: 14; radius: 7; color: Theme.glitch }
                    Repeater {
                        model: 8
                        Rectangle {
                            required property int index
                            x: -0.5
                            y: -19
                            width: 1
                            height: 4
                            color: Qt.alpha(Theme.glitch, 0.7)
                            transform: Rotation { origin.x: 0.5; origin.y: 19; angle: index * 45 }
                        }
                    }
                }
                // the moon, its lit part drawn for the phase
                Canvas {
                    id: moon
                    visible: !sky.day
                    x: sky.body.x - width / 2
                    y: sky.body.y - height / 2
                    width: Math.ceil(26 * root.u)
                    height: width
                    property real phase: sky.phase
                    onPhaseChanged: requestPaint()
                    onWidthChanged: requestPaint()
                    onPaint: {
                        const g = getContext("2d"), r = 8, cx = 13, cy = 13;
                        g.reset();
                        // drawn on a 26px grid, scaled to the clock's size
                        g.scale(width / 26, height / 26);
                        // the outer ring, as the sun's, and the dark side near black inside a faint outline
                        g.strokeStyle = Qt.alpha(Theme.fg, 0.35);
                        g.lineWidth = 1;
                        g.beginPath();
                        g.arc(cx, cy, 12.5, 0, 2 * Math.PI);
                        g.stroke();
                        g.fillStyle = Qt.alpha(Theme.bg, 0.9);
                        g.strokeStyle = Qt.alpha(Theme.fg, 0.45);
                        g.beginPath();
                        g.arc(cx, cy, r, 0, 2 * Math.PI);
                        g.fill();
                        g.stroke();
                        // the lit part: down the lit edge, back up the terminator, a half ellipse whose width
                        // runs from the lit edge at new moon to the far edge at full
                        const side = moon.phase < 0.5 ? 1 : -1, k = Math.cos(2 * Math.PI * moon.phase);
                        g.fillStyle = Theme.fg;
                        g.beginPath();
                        g.moveTo(cx, cy - r);
                        for (let i = 1; i <= 24; i++) {
                            const t = i / 24 * Math.PI;
                            g.lineTo(cx + side * r * Math.sin(t), cy - r * Math.cos(t));
                        }
                        for (let i = 23; i >= 0; i--) {
                            const t = i / 24 * Math.PI;
                            g.lineTo(cx + side * k * r * Math.sin(t), cy - r * Math.cos(t));
                        }
                        g.closePath();
                        g.fill();
                    }
                }
                // the weather beside it, toward the middle, glowing in its body's colour to stand off the lines
                Column {
                    id: tag
                    // coral by day; white at night, since the moonlight teal is too close to the lines
                    readonly property color tone: sky.day ? Theme.glitch : Theme.bright
                    visible: Weather.ready
                    x: sky.body.x + 22 * root.u
                    y: sky.body.y - height / 2
                    layer.enabled: true
                    layer.effect: MultiEffect {
                        shadowEnabled: true
                        shadowColor: tag.tone
                        shadowOpacity: 0.9
                        shadowBlur: 0.5
                        shadowHorizontalOffset: 0
                        shadowVerticalOffset: 0
                        blurMax: 16
                    }
                    Text {
                        text: Math.round(Weather.temp) + "°"
                        color: Theme.bright
                        font.family: Theme.text
                        font.weight: Font.DemiBold
                        font.pixelSize: Math.round(22 * root.u)
                    }
                    Text {
                        text: Weather.description.toUpperCase()
                        color: sky.day ? Qt.lighter(tag.tone, 1.25) : Qt.alpha(tag.tone, 0.85)
                        font.family: Theme.mono
                        font.pixelSize: Math.round(9 * root.u)
                        font.letterSpacing: 2
                    }
                }
            }

            // ACCESS GRANTED under the window, decoding through random glyphs as the flare rises
            Text {
                readonly property string target: "ACCESS GRANTED"
                readonly property int resolved: Math.floor(root.flare * target.length)
                visible: root.flare > 0
                x: win.x0 + (win.x1 - win.x0 - width) / 2
                y: win.yb + 16
                text: target.split("").map((ch, i) => i < resolved || ch === " " ? ch : "#%&@$*+=?/<>01ΛΞΣ"[Math.floor(Math.random() * 17)]).join("")
                color: root.hot
                font.family: Theme.mono
                font.pixelSize: Math.round(13 * root.u)
                font.letterSpacing: 4
            }

            // the reading window: a drafted band along the three o'clock radius, its lines running past the corners
            Item {
                id: win
                readonly property real x0: root.c + 76 * root.u
                readonly property real x1: root.c + 304 * root.u
                readonly property real ya: root.c - 38 * root.u
                readonly property real yb: root.c + 38 * root.u
                readonly property real o: 8

                Rectangle { x: win.x0; y: win.ya; width: win.x1 - win.x0; height: win.yb - win.ya; color: Qt.alpha(root.hot, 0.06 + 0.16 * root.flare); opacity: 1 - 4 * root.coreDust }
                Rectangle { x: win.x0 - win.o; y: win.ya; width: win.x1 - win.x0 + 2 * win.o; height: 1; color: Qt.alpha(root.hot, 0.6) }
                Rectangle { x: win.x0 - win.o; y: win.yb; width: win.x1 - win.x0 + 2 * win.o; height: 1; color: Qt.alpha(root.hot, 0.6) }
                Rectangle { x: win.x0; y: win.ya - win.o; width: 1; height: win.yb - win.ya + 2 * win.o; color: Qt.alpha(root.hot, 0.6) }
                Rectangle { x: win.x1; y: win.ya - win.o; width: 1; height: win.yb - win.ya + 2 * win.o; color: Qt.alpha(root.hot, 0.6) }
                // the offset outline behind it
                Rectangle { x: win.x0 + 5; y: win.yb + 5; width: win.x1 - win.x0 + 1; height: 1; color: Qt.alpha(root.hot, 0.22) }
                Rectangle { x: win.x1 + 5; y: win.ya + 5; width: 1; height: win.yb - win.ya + 1; color: Qt.alpha(root.hot, 0.22) }
                // crosses at the corners, coral at the inner top
                Cross { x: win.x0; y: win.ya; tint: Theme.glitch }
                Cross { x: win.x1; y: win.yb; tint: root.hot }
            }

            // the date in the middle
            Column {
                anchors.centerIn: parent
                spacing: 4
                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: Qt.formatDate(root.now, "ddd").toUpperCase()
                    color: Theme.glitch
                    font.family: Theme.mono
                    font.pixelSize: Math.round(14 * root.u)
                    font.letterSpacing: 5
                }
                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: Qt.formatDate(root.now, "dd")
                    color: Theme.bright
                    font.family: Theme.text
                    font.weight: Font.DemiBold
                    font.pixelSize: Math.round(26 * root.u)
                }
                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: Qt.formatDate(root.now, "MMM yyyy").toUpperCase()
                    color: Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: Math.round(10 * root.u)
                    font.letterSpacing: 3
                }
            }
        }
    }

    component Cross: Item {
        property color tint: Theme.glitch
        Rectangle { x: -4; width: 9; height: 1; color: parent.tint }
        Rectangle { y: -4; width: 1; height: 9; color: parent.tint }
    }

    // one numbered ring; its value sits in the reading window
    component Tumbler: Atomize {
        id: ring

        required property int slot
        required property string key
        required property int count
        required property real radius
        required property real tick
        required property int every
        required property real big
        required property real small
        property bool smooth: false

        readonly property real step: 360 / count
        readonly property real turns: root.tot[key] - Math.floor(root.base[key] / count) * count

        anchors.fill: parent
        progress: root.dust[slot] ?? 0
        tint: root.hot
        transform: Rotation { origin.x: root.c; origin.y: root.c; angle: root.turns[ring.slot] ?? 0 }
        rotation: -turns * step - (root.whirling ? 360 * (key === "m" ? -1 : 1) : 0)
        Behavior on rotation {
            NumberAnimation {
                // the seconds glide lands before the next tick, or the ring falls behind and the second leaves the window
                duration: root.whirling ? 1400 + (ring.key === "s" ? 300 : ring.key === "m" ? 150 : 0) : ring.smooth ? 900 : 700
                easing.type: root.whirling ? Easing.InOutCubic : ring.smooth ? Easing.Linear : Easing.OutBack
            }
        }

        // the track the ticks ride on
        Rectangle {
            anchors.centerIn: parent
            width: 2 * (ring.tick - 6) * root.u
            height: width
            radius: width / 2
            color: "transparent"
            border.color: Qt.alpha(Theme.accent, 0.16)
            border.width: 1
        }

        Repeater {
            model: ring.count

            Item {
                id: cell
                required property int index
                readonly property real a: index * ring.step
                // how far this mark is from the window, in degrees
                readonly property real rel: Math.abs(((a + ring.rotation) % 360 + 540) % 360 - 180)
                // whichever mark is in the window, so a gliding ring never lights the wrong one
                readonly property bool on: rel < ring.step / 2
                readonly property bool major: index % ring.every === 0
                // inside the window's band, where only the value itself shows
                readonly property bool inside: rel < Math.atan2(48, ring.radius) * 180 / Math.PI

                width: ring.width
                height: ring.height
                rotation: a

                Rectangle {
                    x: root.c + ring.tick * root.u
                    y: root.c - height / 2
                    width: (cell.major ? 12 : 7) * root.u
                    height: cell.on ? 2.4 : 1
                    color: cell.on ? (ring.key === "s" && !root.auth.denied ? Theme.glitch : root.hot) : cell.major ? Theme.muted : Theme.dim
                    visible: !cell.inside
                    opacity: Math.max(0.06, 1 - cell.rel / 140)
                }

                Text {
                    visible: cell.on || cell.major && !cell.inside
                    x: root.c + ring.radius * root.u - width / 2
                    y: root.c - height / 2
                    text: root.pad(ring.key === "h" && root.twelve && cell.index === 0 ? 12 : cell.index)
                    color: cell.on ? (ring.key === "h" ? Theme.bright : root.hot) : Theme.muted
                    opacity: cell.on ? 1 : Math.max(0.04, 1 - cell.rel / 100)
                    font.family: Theme.text
                    font.weight: Font.DemiBold
                    font.pixelSize: Math.round((cell.on ? ring.big : ring.small) * root.u)
                    Behavior on font.pixelSize { NumberAnimation { duration: 300 } }
                }
            }
        }
    }
}
