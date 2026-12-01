// The vault, in a 900px square: tumbler rings for the time, key ring, history ring, gauges, waveform
import QtQuick
import QtQuick.Shapes
import qs.services
import qs.theme

Item {
    id: root

    required property var auth
    required property var stats
    property date now: new Date()

    readonly property real c: 450
    readonly property bool twelve: Config.clock.twelveHour
    readonly property color hot: auth.denied ? Theme.alert : Theme.accent
    // extra rotation while PAM checks
    property real spin: 0
    readonly property Item body: body

    width: 900
    height: 900

    function pad(n) {
        return String(n).padStart(2, "0");
    }

    // monotonic counts, so the rings never turn backwards at the wrap
    function totals(d) {
        const day = Math.floor(d.getTime() / 86400000) - 20000;
        const h = day * 24 + d.getHours(), m = h * 60 + d.getMinutes();
        return { h, m, s: m * 60 + d.getSeconds() };
    }
    readonly property var base: totals(new Date())
    readonly property var tot: totals(now)

    Connections {
        target: root.auth
        function onStateChanged() {
            if (root.auth.busy)
                root.spin += 360;
        }
        function onKeyed() {
            ghostAnim.restart();
            jolt.restart();
        }
    }

    // a top-based angle, clockwise, to a point
    function at(r, deg) {
        const a = deg * Math.PI / 180;
        return Qt.point(c + r * Math.sin(a), c - r * Math.cos(a));
    }

    function rgba(col, a) {
        return `rgba(${Math.round(col.r * 255)},${Math.round(col.g * 255)},${Math.round(col.b * 255)},${a === undefined ? col.a : a})`;
    }

    Item {
        id: body
        anchors.fill: parent
        transformOrigin: Item.Center

        // the vault opens outward once PAM says yes
        scale: root.auth.granted ? 1.5 : 1
        opacity: root.auth.granted ? 0 : 1
        Behavior on scale { NumberAnimation { duration: 900; easing.type: Easing.InCubic } }
        Behavior on opacity { NumberAnimation { duration: 900; easing.type: Easing.InCubic } }

        transform: Translate { id: joltShift }

        SequentialAnimation {
            id: jolt
            NumberAnimation { target: joltShift; property: "x"; to: root.auth.hits % 2 ? -4 : 4; duration: 45 }
            NumberAnimation { target: joltShift; property: "x"; to: root.auth.hits % 2 ? 3 : -3; duration: 45 }
            NumberAnimation { target: joltShift; property: "x"; to: 0; duration: 60 }
        }

        // glass behind the rings, slightly darker than the screen tint
        Rectangle {
            anchors.centerIn: parent
            width: 800
            height: 800
            radius: 400
            color: Qt.alpha(Theme.bg, 0.25)
            border.color: Theme.line
            border.width: 1
        }

        Orbit {
            vault: root
            anchors.fill: parent
        }

        Waveform {
            vault: root
            anchors.fill: parent
        }

        CurvedText {
            vault: root
            text: Qt.formatDate(root.now, "dddd · dd MMMM yyyy").toUpperCase()
            radius: 386
            angle: 0
            color: Theme.fg
            pixelSize: 15
            family: Theme.text
            weight: Font.DemiBold
            advance: 15
        }
        CurvedText {
            vault: root
            text: "POWER " + Battery.percent + "% · " + (Battery.charging ? "CHARGING" : "DISCHARGING")
            radius: 386
            angle: 270
            visible: Battery.present
        }
        CurvedText {
            vault: root
            text: "LINK · BT · TUNNEL"
            radius: 386
            angle: 90
        }
        CurvedText {
            vault: root
            text: !Media.player ? "AUDIO · IDLE" : (Media.playing ? "AUDIO · PLAYING" : "AUDIO · PAUSED") + (Audio.ready ? " · VOL " + (Audio.muted ? "MUTED" : Audio.volume) : "")
            radius: 386
            angle: 180
            flip: true
        }

        Tumbler {
            vault: root
            key: "h"
            count: root.twelve ? 12 : 24
            radius: 168
            tick0: 196
            tick1: 206
            every: 1
            big: 62
            small: 15
            value: root.twelve ? root.now.getHours() % 12 : root.now.getHours()
        }
        Tumbler {
            vault: root
            key: "m"
            count: 60
            radius: 238
            tick0: 262
            tick1: 270
            every: 5
            big: 40
            small: 13
            value: root.now.getMinutes()
        }
        Tumbler {
            vault: root
            key: "s"
            count: 60
            radius: 296
            tick0: 314
            tick1: 322
            every: 5
            big: 24
            small: 12
            smooth: true
            value: root.now.getSeconds()
        }

        KeyRing {
            vault: root
            anchors.fill: parent
        }

        // the inner disc the input HUD assembles over
        Rectangle {
            anchors.centerIn: parent
            width: 192
            height: 192
            radius: 96
            color: Qt.alpha(Theme.bg, 0.62)
            border.color: root.auth.denied ? Theme.alert : root.auth.busy ? Theme.accent : Theme.raised
            border.width: 1
        }

        // the reading slot at the bottom, where the time is read
        SlotLens {
            anchors.fill: parent
            auth: root.auth
            second: root.now.getSeconds()
            minute: root.now.getMinutes()
            hour: root.now.getHours()
        }

        // ghost copies of the time that jitter off the numbers on each keystroke
        Item {
            id: ghosts
            anchors.fill: parent
            opacity: 0
            readonly property color tint: root.auth.hits % 2 ? Theme.glitch : Theme.accent
            transform: Translate { id: ghostShift }

            Repeater {
                model: [[168, 62, root.twelve ? (root.now.getHours() % 12 || 12) : root.now.getHours()], [238, 40, root.now.getMinutes()], [296, 24, root.now.getSeconds()]]
                Text {
                    required property var modelData
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: root.c + modelData[0] - height / 2
                    text: root.pad(modelData[2])
                    color: ghosts.tint
                    font.family: Theme.text
                    font.weight: Font.DemiBold
                    font.pixelSize: modelData[1]
                }
            }

            ParallelAnimation {
                id: ghostAnim
                SequentialAnimation {
                    NumberAnimation { target: ghostShift; property: "x"; from: root.auth.hits % 2 ? 10 : -10; to: root.auth.hits % 2 ? -7 : 7; duration: 100 }
                    NumberAnimation { target: ghostShift; property: "x"; to: 2; duration: 160 }
                }
                NumberAnimation { target: ghosts; property: "opacity"; from: 0.6; to: 0; duration: 260 }
            }
        }

        InputHud {
            anchors.centerIn: parent
            auth: root.auth
            caps: root.stats.caps
        }
    }

    // one numbered ring; the value on it sits in the slot at the bottom
    component Tumbler: Item {
        required property Item vault
        id: ring

        required property string key
        required property int count
        required property real radius
        required property real tick0
        required property real tick1
        required property int every
        required property real big
        required property real small
        required property int value
        property bool smooth: false

        readonly property real step: 360 / count
        readonly property real turns: vault.tot[key] - Math.floor(vault.base[key] / count) * count
        readonly property bool whirling: vault.auth.busy || vault.auth.granted

        anchors.fill: parent
        rotation: -turns * step - (whirling ? vault.spin * (key === "m" ? -1 : 1) : 0)
        Behavior on rotation {
            NumberAnimation {
                duration: ring.whirling ? 1400 + (ring.key === "s" ? 300 : ring.key === "m" ? 150 : 0) : ring.smooth ? 1000 : 700
                easing.type: ring.whirling ? Easing.InOutCubic : ring.smooth ? Easing.Linear : Easing.OutBack
            }
        }

        Rectangle {
            parent: vault.body
            anchors.centerIn: parent
            width: ring.tick0 * 2 - 12
            height: width
            radius: width / 2
            color: "transparent"
            border.color: Theme.selection
            border.width: 1
            z: -1
        }

        Repeater {
            model: ring.count

            Item {
                id: cell
                required property int index
                readonly property real a: index * ring.step
                // how far this mark is from the slot, in degrees
                readonly property real rel: Math.abs(((a + ring.rotation) % 360 + 540) % 360 - 180)
                readonly property bool on: index === ring.value
                readonly property bool major: index % ring.every === 0

                width: ring.width
                height: ring.height
                rotation: a

                Rectangle {
                    x: vault.c - width / 2
                    y: vault.c + ring.tick0
                    width: cell.on ? 2.4 : 1
                    height: ring.tick1 - ring.tick0 + (cell.major ? 4 : 0)
                    color: cell.on ? (ring.key === "s" && !vault.auth.denied ? Theme.glitch : vault.hot) : cell.major ? Theme.muted : Theme.dim
                    opacity: cell.on ? 1 : Math.max(0.05, 1 - cell.rel / 120)
                }

                Text {
                    visible: cell.major || cell.on
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: vault.c + ring.radius - height / 2
                    text: vault.pad(ring.key === "h" && vault.twelve && cell.index === 0 ? 12 : cell.index)
                    color: cell.on ? vault.hot : Theme.muted
                    opacity: cell.on ? 1 : Math.max(0.04, 1 - cell.rel / 90)
                    font.family: Theme.text
                    font.weight: Font.DemiBold
                    font.pixelSize: cell.on ? ring.big : ring.small
                    Behavior on font.pixelSize { NumberAnimation { duration: 300 } }
                }
            }
        }
    }

    // 24 segments; one lights per character and the ring clicks round a notch
    component KeyRing: Canvas {
        required property Item vault
        id: keys

        readonly property int n: Math.min(vault.auth.buffer.length, 24)
        rotation: -n * 15 - (vault.auth.busy ? vault.spin : 0)
        Behavior on rotation {
            NumberAnimation {
                duration: vault.auth.busy ? 1400 : 250
                easing.type: vault.auth.busy ? Easing.InOutCubic : Easing.OutBack
                easing.overshoot: 3
            }
        }

        onNChanged: requestPaint()
        Connections {
            target: vault.auth
            function onStateChanged() { keys.requestPaint(); }
        }

        onPaint: {
            const g = getContext("2d");
            g.clearRect(0, 0, width, height);
            for (let i = 0; i < 24; i++) {
                let col = Theme.selection, w = 6;
                if (vault.auth.granted)
                    col = Theme.accent;
                else if (vault.auth.denied)
                    col = Qt.alpha(Theme.alert, 0.6);
                else if (vault.auth.busy)
                    col = i < n ? Theme.muted : Theme.selection;
                else if (i < n) {
                    col = i === n - 1 ? Theme.accent : Theme.fg;
                    w = i === n - 1 ? 9 : 6;
                }
                // segments start at the bottom, under the slot
                const a0 = (90 + i * 15 + 2) * Math.PI / 180, a1 = (90 + (i + 1) * 15 - 2) * Math.PI / 180;
                g.strokeStyle = vault.rgba(col);
                g.lineWidth = w;
                g.beginPath();
                g.arc(vault.c, vault.c, 126, a0, a1, false);
                g.stroke();
            }
        }
    }

    // since-lock history (CPU area, network trace) and the battery and link gauges
    component Orbit: Canvas {
        required property Item vault
        id: orbit

        Connections {
            target: vault.stats
            function onCpuChanged() { orbit.requestPaint(); }
        }
        Connections {
            target: Battery
            function onPercentChanged() { orbit.requestPaint(); }
        }
        Connections {
            target: Net
            function onStrengthChanged() { orbit.requestPaint(); }
        }

        function ray(g, r1, r2, deg) {
            const p = vault.at(r1, deg), q = vault.at(r2, deg);
            g.moveTo(p.x, p.y);
            g.lineTo(q.x, q.y);
        }

        onPaint: {
            const g = getContext("2d");
            g.clearRect(0, 0, width, height);
            const cpu = vault.stats.cpu, net = vault.stats.net, k = cpu.length;

            // newest sample at the top, older ones counter-clockwise, 2 degrees each
            if (k > 1) {
                g.beginPath();
                cpu.forEach((v, i) => {
                    const p = vault.at(400 + v * 0.45, -(k - 1 - i) * 2);
                    i ? g.lineTo(p.x, p.y) : g.moveTo(p.x, p.y);
                });
                for (let i = 0; i < k; i++) {
                    const p = vault.at(400, -i * 2);
                    g.lineTo(p.x, p.y);
                }
                g.closePath();
                g.fillStyle = vault.rgba(Theme.accent, 0.1);
                g.fill();

                g.beginPath();
                cpu.forEach((v, i) => {
                    const p = vault.at(400 + v * 0.45, -(k - 1 - i) * 2);
                    i ? g.lineTo(p.x, p.y) : g.moveTo(p.x, p.y);
                });
                g.strokeStyle = vault.rgba(Theme.accent, 0.55);
                g.lineWidth = 1;
                g.stroke();

                g.beginPath();
                net.forEach((v, i) => {
                    const p = vault.at(400 + Math.min(32, v * 3.6), -(net.length - 1 - i) * 2);
                    i ? g.lineTo(p.x, p.y) : g.moveTo(p.x, p.y);
                });
                g.setLineDash([2, 3]);
                g.strokeStyle = vault.rgba(Theme.glitch, 0.5);
                g.stroke();
                g.setLineDash([]);
            }
            g.beginPath();
            ray(g, 398, 436, 0);
            g.strokeStyle = vault.rgba(Theme.glitch, 1);
            g.lineWidth = 1.5;
            g.stroke();

            // battery: 40 ticks on the left
            if (Battery.present) {
                const lit = Math.round(Battery.percent / 100 * 40);
                for (let i = 0; i < 40; i++) {
                    g.beginPath();
                    ray(g, 352, 366, 232 + i * 1.9);
                    g.strokeStyle = vault.rgba(i < lit ? (Battery.low ? Theme.alert : Theme.fg) : Theme.selection, 1);
                    g.lineWidth = 2;
                    g.stroke();
                }
            }

            // link: Wi-Fi strength, Bluetooth, tunnel, ten ticks each on the right
            const groups = [Math.round(Net.strength / 10), Bt.connected > 0 ? 10 : Bt.enabled ? 4 : 0, Vpn.upProvider !== null || Vpn.nmActive !== null ? 10 : 0];
            for (let i = 0; i < 30; i++) {
                const grp = Math.floor(i / 10), on = i % 10 < groups[grp];
                g.beginPath();
                ray(g, 352, i % 10 === 0 ? 370 : 364, 52 + i * 2.6);
                g.strokeStyle = vault.rgba(on ? Theme.fg : Theme.selection, 1);
                g.lineWidth = i % 10 === 0 ? 2 : 1.5;
                g.stroke();
            }
        }
    }

    // three traces round the vault from the cava levels, plus spokes where they peak
    component Waveform: Canvas {
        required property Item vault
        id: wave

        Timer {
            interval: Media.playing ? 33 : 200
            running: wave.visible
            repeat: true
            onTriggered: wave.requestPaint()
        }

        function level(levels, th) {
            const n = levels.length;
            if (!n)
                return 0;
            // mirrored round the circle so the ends meet at the top
            const f = th / (2 * Math.PI), x = (f < 0.5 ? f * 2 : (1 - f) * 2) * (n - 1);
            const i = Math.floor(x), t = x - i;
            return ((levels[i] || 0) * (1 - t) + (levels[Math.min(n - 1, i + 1)] || 0) * t) / 100;
        }

        onPaint: {
            const g = getContext("2d");
            g.clearRect(0, 0, width, height);
            const lv = Media.playing ? Media.levels : [], t = Date.now() / 1000, red = vault.auth.denied;
            const R = 338;
            const trace = (sign, amp, col, a, lw, shift) => {
                g.beginPath();
                for (let d = 0; d <= 360; d += 2) {
                    const th = d * Math.PI / 180;
                    const v = lv.length ? level(lv, (th + shift) % (2 * Math.PI)) * (0.8 + 0.2 * Math.sin(th * 9 + t * 4)) : 0.03 * (1 + Math.sin(t * 1.5));
                    const p = vault.at(R + sign * v * amp, d);
                    d ? g.lineTo(p.x, p.y) : g.moveTo(p.x, p.y);
                }
                g.closePath();
                g.strokeStyle = vault.rgba(red ? Theme.alert : col, a);
                g.lineWidth = lw;
                g.stroke();
            };
            trace(1, 16, Theme.accent, 0.55, 1.2, 0);
            trace(-1, 12, Theme.glitch, 0.45, 1, 0.6);
            trace(1, 7, Theme.muted, 0.5, 1, 2.1);
            if (!lv.length)
                return;
            g.beginPath();
            for (let d = 0; d < 360; d += 4) {
                const v = level(lv, d * Math.PI / 180);
                if (v < 0.45)
                    continue;
                const p = vault.at(R - 2 - v * 14, d), q = vault.at(R + 2 + v * 18, d);
                g.moveTo(p.x, p.y);
                g.lineTo(q.x, q.y);
            }
            g.strokeStyle = vault.rgba(red ? Theme.alert : Theme.accent, 0.35);
            g.lineWidth = 1;
            g.stroke();
        }
    }

    // text set along a circle; flip reads left to right along the bottom
    component CurvedText: Item {
        required property Item vault
        id: curve

        property string text: ""
        property real radius: 386
        // centre of the text, degrees clockwise from the top
        property real angle: 0
        property bool flip: false
        property color color: Theme.muted
        property int pixelSize: 13
        property string family: Theme.mono
        property int weight: Font.Normal
        // px between letter centres
        property real advance: 12

        anchors.fill: parent

        Repeater {
            model: curve.text.length

            Item {
                required property int index
                readonly property real deg: curve.advance / curve.radius * 180 / Math.PI
                readonly property real offset: (index - (curve.text.length - 1) / 2) * deg

                width: curve.width
                height: curve.height
                rotation: curve.flip ? curve.angle - 180 - offset : curve.angle + offset

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: curve.flip ? vault.c + curve.radius - height / 2 : vault.c - curve.radius - height / 2
                    text: curve.text[parent.index]
                    color: curve.color
                    font.family: curve.family
                    font.pixelSize: curve.pixelSize
                    font.weight: curve.weight
                }
            }
        }
    }
}
