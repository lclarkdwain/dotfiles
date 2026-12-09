// One lock screen: blurred wallpaper on drafting paper, the orbit clock with a key ring, the passphrase frame, a top rail
// with the power keys, and side panels in drafting frames; shows nothing private
import QtQuick
import QtQuick.Effects
import Quickshell
import qs.components
import qs.services
import qs.theme


Item {
    id: root

    required property var auth
    required property var stats
    property bool preview: false
    readonly property date now: clock.date
    // the clock, its orbit and the passphrase size to the screen's height, 1080 being the reference
    readonly property real fit: Math.max(0.7, Math.min(1.6, height / 1080))

    signal closePreview

    function pad(n) {
        return String(n).padStart(2, "0");
    }

    SystemClock {
        id: clock
        precision: SystemClock.Seconds
    }

    Connections {
        target: root.auth
        function onKeyed() {
            lockDial.kick(0.22);
        }
        function onHurried() {
            root.jumpToFade();
        }
        function onFailed() {
            shake.restart();
            lockDial.kick(0.5);
        }
        function onStateChanged() {
            if (root.auth.granted) {
                opener.restart();
            } else {
                opener.stop();
                skipper.stop();
                root.opening = 0;
            }
        }
    }

    // the unlock, 0..1 over auth.openingMs: the vault turns and clicks, then breaks into atoms and fades
    property real opening: 0
    // the same, in seconds
    readonly property real t: opening * root.auth.openingMs / 1000
    readonly property real fadeAt: 2.3

    function clamp01(v) {
        return Math.max(0, Math.min(1, v));
    }
    // layers outermost first: three halo layers, the key ring, seconds, minutes, hours, then the core
    readonly property var swing: [90, -135, 180, -90, 360, -360, 360]
    function turn(i) {
        const u = clamp01((t - 0.05 - i * 0.12) / 0.3), c1 = 1.70158, c3 = c1 + 1;
        // eases out past the mark and settles back: the click
        return swing[i] * (u <= 0 ? 0 : 1 + c3 * Math.pow(u - 1, 3) + c1 * Math.pow(u - 1, 2));
    }
    function dust(i) {
        return clamp01((t - 1.4 - i * 0.09) / 0.42);
    }
    // the one click once every ring is home
    readonly property real click: t > 1.07 && t < 1.2 ? Math.sin((t - 1.07) / 0.13 * Math.PI) : 0
    readonly property real flare: clamp01((t - 1.07) / 0.18)

    function jumpToFade() {
        if (t >= fadeAt || !opener.running)
            return;
        opener.stop();
        opening = fadeAt * 1000 / root.auth.openingMs;
        skipper.start();
    }
    NumberAnimation {
        id: skipper
        target: root
        property: "opening"
        to: 1
        duration: root.auth.skipMs
    }

    NumberAnimation {
        id: opener
        target: root
        property: "opening"
        from: 0
        to: 1
        duration: root.auth.openingMs
    }

    // keys feed the shared buffer, whichever screen has focus
    Item {
        id: keyTarget
        anchors.fill: parent
        focus: true
        Component.onCompleted: forceActiveFocus()
        // take key focus back whenever it's lost; nothing else on the lock takes keys
        onActiveFocusChanged: if (!activeFocus)
            Qt.callLater(() => keyTarget.forceActiveFocus())

        Keys.onPressed: event => {
            if (root.auth.granted) {
                if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Escape)
                    root.auth.hurry();
            } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                root.auth.submit();
            else if (event.key === Qt.Key_Backspace)
                (event.modifiers & Qt.ControlModifier) ? root.auth.clear() : root.auth.erase();
            else if (event.key === Qt.Key_Escape)
                root.preview && root.auth.buffer === "" ? root.closePreview() : root.auth.clear();
            else if (event.text !== "" && Array.from(event.text).length === 1 && event.text.charCodeAt(0) >= 32)
                root.auth.type(event.text);
            event.accepted = true;
        }
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.bg
    }

    // the wallpaper, not a screen capture: capturing on wake crashed Hyprland
    Image {
        id: wall
        anchors.fill: parent
        source: "file://" + (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/wallpaper"
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        cache: false
        sourceSize.width: root.width
        visible: false
    }

    // the sharp wallpaper the screen fades away from
    Image {
        anchors.fill: parent
        source: wall.source
        fillMode: Image.PreserveAspectCrop
        sourceSize.width: root.width
        asynchronous: true
        visible: root.t > root.fadeAt - 0.1
    }

    // everything that fades on unlock: blurred wallpaper, tint and content
    Item {
        id: face
        anchors.fill: parent
        opacity: 1 - root.clamp01((root.t - root.fadeAt) / 0.3)

        MultiEffect {
            anchors.fill: parent
            source: wall
            visible: wall.status === Image.Ready
            blurEnabled: true
            blur: 1
            blurMax: 64
            saturation: -0.2
        }

        Rectangle {
            anchors.fill: parent
            color: Qt.alpha(Theme.bg, 0.74)
        }

        // faint drafting paper: a static grid, crosses where every fourth line meets
        Canvas {
            anchors.fill: parent
            onPaint: {
                const g = getContext("2d"), step = 48;
                g.clearRect(0, 0, width, height);
                g.fillStyle = Qt.alpha(Theme.accent, 0.035);
                for (let x = (width / 2) % step; x < width; x += step)
                    g.fillRect(Math.round(x), 0, 1, height);
                for (let y = (height / 2) % step; y < height; y += step)
                    g.fillRect(0, Math.round(y), width, 1);
                g.fillStyle = Qt.alpha(Theme.accent, 0.16);
                for (let x = (width / 2) % (4 * step); x < width; x += 4 * step)
                    for (let y = (height / 2) % (4 * step); y < height; y += 4 * step) {
                        g.fillRect(Math.round(x) - 4, Math.round(y), 9, 1);
                        g.fillRect(Math.round(x), Math.round(y) - 4, 1, 9);
                    }
            }
            onWidthChanged: requestPaint()
            onHeightChanged: requestPaint()
        }

        Item {
            id: content
            anchors.fill: parent
            transform: Translate { id: shakeShift }

            SequentialAnimation {
                id: shake
                NumberAnimation { target: shakeShift; property: "x"; to: -16; duration: 50 }
                NumberAnimation { target: shakeShift; property: "x"; to: 12; duration: 60 }
                NumberAnimation { target: shakeShift; property: "x"; to: -8; duration: 60 }
                NumberAnimation { target: shakeShift; property: "x"; to: 4; duration: 60 }
                NumberAnimation { target: shakeShift; property: "x"; to: 0; duration: 60 }
            }

            OrbitHalo {
                id: halo
                anchors.centerIn: lockDial
                width: 820 * root.fit
                height: width
                sign: lockDial.hot
                turns: [root.turn(0), root.turn(1), root.turn(2)]
                dust: [root.dust(0), root.dust(1), root.dust(2)]
                scale: 1 + 0.02 * root.click
            }
            OrbitClock {
                id: lockDial
                x: (parent.width - width) / 2
                y: parent.height * 0.5 - height / 2 - 80 * root.fit
                width: 680 * root.fit
                height: 680 * root.fit
                now: root.now
                auth: root.auth
                turns: [root.turn(4), root.turn(5), root.turn(6)]
                dust: [root.dust(4), root.dust(5), root.dust(6)]
                coreDust: root.dust(7)
                flare: root.flare
                scale: 1 + 0.02 * root.click
            }
            // the music round the clock's rim, gone once the breakdown starts
            RimWave {
                anchors.centerIn: lockDial
                width: lockDial.width + 120 * root.fit
                height: width
                inner: lockDial.width / 640 * 300 + 3
                reach: 30 * root.fit
                tone: lockDial.hot
                visible: Media.playing && Media.levels.length > 0
                opacity: 1 - root.clamp01((root.t - 1.4) / 0.3)
            }
            Atomize {
                anchors.centerIn: lockDial
                width: lockDial.width + 44 * root.fit
                height: width
                progress: root.dust(3)
                tint: lockDial.hot
                rotation: root.turn(3)
                scale: 1 + 0.02 * root.click
                KeyRing {
                    anchors.fill: parent
                    auth: root.auth
                }
            }
            PassFrame {
                id: pass
                anchors.horizontalCenter: parent.horizontalCenter
                y: lockDial.y + lockDial.height / 2 + halo.height / 2 + 6 * root.fit
                scale: root.fit
                transformOrigin: Item.Top
                auth: root.auth
                caps: root.stats.caps
                away: root.t > 0.15
            }

            // the top rail: the name and the session's state left, the power keys right
            Item {
                x: 56
                y: 40
                width: parent.width - 112
                height: 46
                opacity: 1 - root.clamp01((root.t - 0.15) / 0.3)

                Column {
                    spacing: 4
                    Text {
                        text: "OVERDRIVE"
                        color: Theme.glitch
                        font.family: Theme.text
                        font.weight: Font.Bold
                        font.pixelSize: 22
                        font.letterSpacing: 10
                    }
                    Text {
                        readonly property int secs: Math.floor((root.now.getTime() - root.stats.lockedAt) / 1000)
                        text: (root.preview ? "PREVIEW · NOT LOCKED" : "SESSION SEALED") + "  //  " + (root.auth.busy ? "HANDSHAKE" : root.auth.denied ? "INTRUSION LOGGED" : "LINK STABLE") + "  //  T+" + root.pad(Math.floor(secs / 3600)) + ":" + root.pad(Math.floor(secs / 60) % 60) + ":" + root.pad(secs % 60)
                        color: root.auth.denied ? Theme.alert : Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 11
                        font.letterSpacing: 3
                    }
                }
                // a rail between them with a tick every 40px
                Rectangle {
                    id: rail
                    x: 330
                    y: 22
                    // stops short of the orbit
                    width: Math.max(0, parent.width / 2 - 430 * root.fit - 330)
                    height: 1
                    color: Qt.alpha(Theme.accent, 0.18)
                    Repeater {
                        model: Math.floor(rail.width / 40)
                        Rectangle { required property int index; x: index * 40; y: -2; width: 1; height: 5; color: Qt.alpha(Theme.accent, index % 5 === 0 ? 0.5 : 0.2) }
                    }
                }
                LockPower {
                    anchors.right: parent.right
                    preview: root.preview
                }
            }

            // left column: other places' time, then what's playing
            Column {
                x: 56
                anchors.verticalCenter: lockDial.verticalCenter
                spacing: 26
                // fixed, so a frame collapsing doesn't pull the others sideways
                width: 340

                LockZones {
                    id: zones
                    now: root.now
                }

                Draft {
                    shown: root.t < 0.20
                    opacity: present ? 1 : 0
                    width: 340
                    visible: zones.zones.length > 0
                    still: true
                    fill: 0.6
                    title: "WORLD TIME"
                    tag: zones.zones.length + " ZONES"

                    Column {
                        width: parent.width
                        spacing: 10
                        Repeater {
                            model: zones.zones

                            Item {
                                id: zone
                                required property int index
                                required property string modelData
                                readonly property date at: zones.zoneDate(index)
                                readonly property int shift: zones.dayShift(at)
                                width: parent.width
                                height: 30

                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: zone.modelData
                                    color: Theme.fgSoft
                                    font.family: Theme.mono
                                    font.pixelSize: 12
                                    font.letterSpacing: 3
                                }
                                Row {
                                    anchors.right: parent.right
                                    anchors.verticalCenter: parent.verticalCenter
                                    spacing: 8
                                    Text {
                                        anchors.verticalCenter: parent.verticalCenter
                                        visible: zone.shift !== 0
                                        text: zone.shift > 0 ? "+1D" : "-1D"
                                        color: Theme.glitch
                                        font.family: Theme.mono
                                        font.pixelSize: 10
                                        font.letterSpacing: 2
                                    }
                                    Text {
                                        text: zones.known(zone.index) ? root.pad(zone.at.getHours()) + ":" + root.pad(zone.at.getMinutes()) : "--:--"
                                        color: zone.shift !== 0 ? Theme.glitch : Theme.bright
                                        font.family: Theme.text
                                        font.weight: Font.DemiBold
                                        font.pixelSize: 22
                                    }
                                }
                                Rectangle { anchors.bottom: parent.bottom; anchors.bottomMargin: -5; width: parent.width; height: 1; color: Qt.alpha(Theme.accent, 0.1); visible: zone.index < zones.zones.length - 1 }
                            }
                        }
                    }
                }

                // what's playing: title and artist, masked in privacy mode, never the cover
                Draft {
                    shown: root.t < 0.30
                    opacity: present ? 1 : 0
                    width: 340
                    visible: Media.player !== null
                    still: true
                    fill: 0.6
                    title: "MEDIA"
                    tag: Media.playing ? "PLAYING" : "PAUSED"
                    sign: Media.playing ? Theme.accent : Theme.dim

                    Column {
                        width: parent.width
                        spacing: 8
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Redact.mask(Media.plain(Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : ""))
                            color: Theme.bright
                            font.family: Theme.text
                            font.weight: Font.DemiBold
                            font.pixelSize: 18
                        }
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Redact.mask(Media.plain(Media.player ? (Media.player.trackArtist || "") : "")).toUpperCase()
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 11
                            font.letterSpacing: 3
                        }
                        LockReadout {
                            width: parent.width
                            label: Media.player && Media.player.length > 0 ? Media.fmt(Media.player.position) : ""
                            value: Media.player && Media.player.length > 0 ? Media.fmt(Media.player.length) : ""
                            tone: Theme.fgSoft
                            level: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                        }
                        Row {
                            anchors.horizontalCenter: parent.horizontalCenter
                            spacing: 6
                            Repeater {
                                model: [["󰒮", "previous"], [Media.playing ? "󰏤" : "󰐊", "toggle"], ["󰒭", "next"]]

                                MouseArea {
                                    id: mediaBtn
                                    required property var modelData
                                    width: 46
                                    height: 34
                                    hoverEnabled: true
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: {
                                        const p = Media.player;
                                        if (!p)
                                            return;
                                        if (modelData[1] === "previous" && p.canGoPrevious)
                                            p.previous();
                                        else if (modelData[1] === "next" && p.canGoNext)
                                            p.next();
                                        else if (modelData[1] === "toggle" && p.canTogglePlaying)
                                            p.togglePlaying();
                                    }
                                    Rectangle {
                                        anchors.fill: parent
                                        color: mediaBtn.containsMouse ? Qt.alpha(Theme.accent, 0.1) : "transparent"
                                        border.color: mediaBtn.containsMouse ? Theme.accent : Qt.alpha(Theme.accent, mediaBtn.modelData[1] === "toggle" ? 0.4 : 0.18)
                                        border.width: 1
                                    }
                                    Text {
                                        anchors.centerIn: parent
                                        text: mediaBtn.modelData[0]
                                        color: mediaBtn.containsMouse ? Theme.accent : mediaBtn.modelData[1] === "toggle" ? Theme.fg : Theme.muted
                                        font.family: Theme.icon
                                        font.pixelSize: 16
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // right column: power, the system's state, held messages
            Column {
                anchors.right: parent.right
                anchors.rightMargin: 56
                anchors.verticalCenter: lockDial.verticalCenter
                spacing: 26
                // fixed, so a frame collapsing doesn't pull the others sideways
                width: 340

                Draft {
                    shown: root.t < 0.40
                    opacity: present ? 1 : 0
                    width: 340
                    still: true
                    fill: 0.6
                    title: "POWER"
                    tag: !Battery.present ? "MAINS" : Battery.full ? "FULL" : Battery.charging ? "CHARGING" : Battery.low ? "LOW" : "DISCHARGING"
                    sign: Battery.low ? Theme.alert : Theme.accent

                    Column {
                        width: parent.width
                        spacing: 10
                        Row {
                            spacing: 12
                            Text {
                                id: pct
                                text: Battery.present ? Battery.percent + "%" : "AC"
                                color: Battery.low ? Theme.alert : Theme.bright
                                font.family: Theme.text
                                font.weight: Font.DemiBold
                                font.pixelSize: 40
                            }
                            Text {
                                anchors.baseline: pct.baseline
                                readonly property int m: Math.round(Battery.timeLeft / 60)
                                text: !Battery.present ? "NO BATTERY" : Battery.full ? "ON MAINS" : m > 0 ? Math.floor(m / 60) + "H " + root.pad(m % 60) + "M " + (Battery.charging ? "TO FULL" : "LEFT") : Battery.charging ? "ON MAINS" : ""
                                color: Theme.muted
                                font.family: Theme.mono
                                font.pixelSize: 12
                                font.letterSpacing: 3
                            }
                        }
                        Seg {
                            visible: Battery.present
                            width: parent.width
                            height: 10
                            count: 30
                            stretch: true
                            value: Battery.percent
                            on: Battery.charging ? Theme.sign.power : Theme.accent
                            off: Qt.alpha(Theme.accent, 0.12)
                            hot: Battery.low
                            hotColor: Theme.alert
                        }
                    }
                }

                Draft {
                    shown: root.t < 0.50
                    opacity: present ? 1 : 0
                    width: 340
                    still: true
                    fill: 0.6
                    title: "SYSTEM"
                    tag: Net.online ? "ONLINE" : "OFFLINE"
                    sign: Net.online ? Theme.accent : Theme.alert

                    Column {
                        width: parent.width
                        spacing: 10
                        LockReadout {
                            width: parent.width
                            label: "LINK"
                            value: !Net.online ? "OFFLINE" : Net.wired ? "WIRED" : "WIRELESS " + Net.strength + "%"
                            hot: !Net.online
                        }
                        LockReadout {
                            width: parent.width
                            label: "TUNNEL"
                            value: Vpn.upProvider ? "VPN ACTIVE" : "DIRECT"
                            tone: Vpn.upProvider ? Theme.sign.power : Theme.fgSoft
                        }
                        LockReadout {
                            width: parent.width
                            label: "CPU"
                            value: SysStats.cpu + "%"
                            level: SysStats.cpu
                            hot: SysStats.cpu > 85
                        }
                        LockReadout {
                            width: parent.width
                            label: "MEMORY"
                            value: SysStats.mem + "%"
                            level: SysStats.mem
                            hot: SysStats.mem > 85
                        }
                        LockReadout {
                            width: parent.width
                            label: "UPTIME"
                            value: root.stats.uptime.toUpperCase()
                            tone: Theme.fgSoft
                        }
                    }
                }

                Draft {
                    shown: root.t < 0.60
                    opacity: present ? 1 : 0
                    width: 340
                    still: true
                    fill: 0.6
                    title: "INBOX"
                    tag: "SEALED"
                    sign: root.stats.held > 0 ? Theme.glitch : Theme.accent

                    Row {
                        spacing: 12
                        Text {
                            id: heldText
                            text: root.pad(root.stats.held)
                            color: root.stats.held > 0 ? Theme.glitch : Theme.muted
                            font.family: Theme.text
                            font.weight: Font.DemiBold
                            font.pixelSize: 30
                        }
                        Text {
                            anchors.baseline: heldText.baseline
                            text: root.stats.held === 1 ? "MESSAGE HELD" : "MESSAGES HELD"
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 12
                            font.letterSpacing: 3
                        }
                    }
                }
            }
        }
    }
}
