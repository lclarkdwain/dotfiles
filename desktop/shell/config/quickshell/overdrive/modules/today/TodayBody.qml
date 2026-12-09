// Today (the clock): the desktop's centrepiece. The bar already shows the plain time, Controls the
// notifications and the system monitor the meters, so this holds what nothing else does: the system's
// identity, time in depth (seconds, zones, codes), the month, the weather and what is playing.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Row {
    id: root

    // the month the calendar shows
    property date month: new Date()
    // other places' time, from the setting; the label is the zone's city
    readonly property var zones: Config.clock.zones.map(tz => {
        const label = tz.split("/").pop().replace(/_/g, " ").toUpperCase();
        const words = label.split(" ");
        // the tag on the dial: initials for two words (NY), else the first three letters (TOK)
        return { label: label, tz: tz, code: words.length > 1 ? words.map(w => w[0]).join("") : label.slice(0, 3) };
    })
    // the World Time row the pointer is on, lit on the dial too
    property int hoverZone: -1
    // minutes east of UTC: local first, then each zone (null: unknown zone), read from date(1) since QML has
    // no time zones
    property var offsets: []
    onZonesChanged: zoneProc.running = true
    property string localZone: ""

    readonly property date now: clock.date
    readonly property real dialSize: Tokens.px(400)

    spacing: Tokens.s6

    // every column ends on one line: each column's last sub-panel takes up the difference
    readonly property real colHeight: Math.max(
        sys.implicitHeight + world.implicitHeight + media.implicitHeight + 2 * left.spacing,
        dialSize + codesPanel.implicitHeight + centre.spacing,
        cal.implicitHeight + atmo.implicitHeight + right.spacing)

    // uptime and kernel refresh only while something shows them
    Component.onCompleted: {
        Telemetry.viewers += 1;
        Media.viewers += 1;
        zoneProc.running = true;
    }
    Component.onDestruction: {
        Telemetry.viewers -= 1;
        Media.viewers -= 1;
    }

    SystemClock {
        id: clock
        precision: SystemClock.Seconds
        // DST moves offsets on the hour at most
        onDateChanged: if (date.getMinutes() === 0 && date.getSeconds() === 0) zoneProc.running = true
    }

    Process {
        id: zoneProc
        // an unknown TZ silently reads as UTC, so check the zone exists first
        command: ["sh", "-c", 'date +"%Z %z"; for z; do if [ -e "/usr/share/zoneinfo/$z" ]; then TZ="$z" date +%z; else echo none; fi; done', "sh"].concat(root.zones.map(z => z.tz))
        stdout: StdioCollector {
            onStreamFinished: {
                const lines = text.trim().split("\n");
                const mins = s => {
                    const m = /([+-])(\d\d)(\d\d)/.exec(s);
                    return m ? (m[1] === "-" ? -1 : 1) * (Number(m[2]) * 60 + Number(m[3])) : null;
                };
                root.localZone = (lines[0] || "").split(" ")[0];
                root.offsets = lines.map(mins);
            }
        }
    }

    function zoneDate(i) {
        const off = root.offsets[i + 1] ?? 0;
        return new Date(now.getTime() + (off - (root.offsets[0] ?? 0)) * 60000);
    }
    // the zone's calendar day against ours: -1 yesterday, 1 tomorrow
    function dayShift(d) {
        return Math.round((Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000);
    }
    // the next sunrise or sunset, from the forecast (the place's own time)
    readonly property string sunrise: Weather.daily.length ? Weather.daily[0].sunrise : ""
    readonly property string sunset: Weather.daily.length ? Weather.daily[0].sunset : ""
    function hm(s) {
        return s ? Number(s.slice(0, 2)) * 60 + Number(s.slice(3, 5)) : -1;
    }
    readonly property int nowMin: now.getHours() * 60 + now.getMinutes()
    readonly property bool daylight: sunrise !== "" && nowMin >= hm(sunrise) && nowMin < hm(sunset)
    readonly property int toSun: daylight ? hm(sunset) - nowMin : (hm(sunrise) - nowMin + 1440) % 1440
    // days since a known new moon, over the synodic month
    readonly property real moonAge: ((now.getTime() - Date.UTC(2000, 0, 6, 18, 14)) / 86400000) % 29.530588853
    readonly property var moon: {
        const names = ["NEW MOON", "WAXING CRESCENT", "FIRST QUARTER", "WAXING GIBBOUS", "FULL MOON", "WANING GIBBOUS", "LAST QUARTER", "WANING CRESCENT"];
        const glyphs = ["󰽤", "󰽧", "󰽡", "󰽨", "󰽢", "󰽦", "󰽣", "󰽥"];
        const i = Math.floor((moonAge / 29.530588853) * 8 + 0.5) % 8;
        return { name: names[i], glyph: glyphs[i], lit: Math.round((1 - Math.cos(moonAge / 29.530588853 * 2 * Math.PI)) / 2 * 100) };
    }

    function isoWeek(d) {
        const t = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
        const day = t.getUTCDay() || 7;
        t.setUTCDate(t.getUTCDate() + 4 - day);
        return Math.ceil(((t - Date.UTC(t.getUTCFullYear(), 0, 1)) / 86400000 + 1) / 7);
    }
    readonly property int dayOfYear: Math.floor((Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()) - Date.UTC(now.getFullYear(), 0, 1)) / 86400000) + 1
    readonly property int daysInYear: (now.getFullYear() % 4 === 0 && now.getFullYear() % 100 !== 0) || now.getFullYear() % 400 === 0 ? 366 : 365

    // ---- left: who this machine is, other places' time, what is playing
    Column {
        id: left
        width: Tokens.px(330)
        spacing: Tokens.s5

        SubPanel {
            id: sys
            width: parent.width
            title: "SYSTEM"
            headerRight: Txt { role: "caption"; text: "● ONLINE"; color: Theme.accentHi }

            Column {
                width: parent.width
                spacing: Tokens.s2

                // the machine's name is the headline
                Neon {
                    width: parent.width
                    height: hostText.implicitHeight
                    lit: true
                    color: Theme.accentHi
                    Txt {
                        id: hostText
                        width: parent.width
                        role: "title"
                        font.pixelSize: Tokens.px(30)
                        elide: Text.ElideRight
                        color: Theme.bright
                        text: Telemetry.host.toUpperCase()
                        Redacted {}
                    }
                }
                Txt {
                    role: "label"
                    color: Theme.accentHi
                    text: "OPERATOR  //  " + Telemetry.user.toUpperCase()
                    Redacted {}
                }
                Item { width: 1; height: Tokens.s3 }
                Repeater {
                    model: [
                        { k: "UPTIME", v: Telemetry.uptime },
                        { k: "KERNEL", v: Telemetry.kernel },
                        { k: "SESSION", v: "HYPRLAND · OVERDRIVE" }
                    ]
                    Item {
                        required property var modelData
                        width: parent.width
                        height: Tokens.px(18)
                        Txt { role: "caption"; text: parent.modelData.k }
                        Txt { anchors.right: parent.right; role: "caption"; color: Theme.fg; text: String(parent.modelData.v || "--").toUpperCase() }
                    }
                }
            }
        }

        SubPanel {
            id: world
            width: parent.width
            title: "WORLD TIME"
            headerRight: Txt { role: "caption"; text: root.localZone }

            Column {
                width: parent.width
                spacing: Tokens.s3
                Repeater {
                    model: root.zones
                    Item {
                        id: zone
                        required property var modelData
                        required property int index
                        readonly property date at: root.zoneDate(index)
                        readonly property bool known: root.offsets.length === 0 || root.offsets[index + 1] !== null
                        readonly property int diff: Math.round(((root.offsets[index + 1] ?? 0) - (root.offsets[0] ?? 0)) / 60)
                        readonly property bool day: at.getHours() >= 6 && at.getHours() < 18
                        readonly property int shift: root.dayShift(at)
                        width: parent.width
                        height: Tokens.px(34)

                        HoverHandler {
                            onHoveredChanged: root.hoverZone = hovered ? zone.index : root.hoverZone === zone.index ? -1 : root.hoverZone
                        }

                        // hovering lights this zone's tag on the dial
                        Txt { role: "label"; color: root.hoverZone === zone.index ? Theme.accentHi : Theme.fg; text: zone.modelData.label }
                        Row {
                            y: Tokens.px(15)
                            spacing: Tokens.s3
                            Txt { role: "caption"; text: !zone.known ? "UNKNOWN ZONE" : (zone.diff >= 0 ? "+" : "") + zone.diff + "H  ·  " + Qt.formatDate(zone.at, "ddd").toUpperCase() }
                            Txt { visible: zone.known && zone.shift !== 0; role: "caption"; font.bold: true; color: Theme.glitch; text: zone.shift < 0 ? "YESTERDAY" : "TOMORROW" }
                        }
                        Txt { visible: zone.known; anchors.right: parent.right; role: "value"; font.pixelSize: Tokens.px(20); color: zone.day ? Theme.accentHi : Theme.muted; text: Qt.formatTime(zone.at, "HH:mm") }
                        Txt { visible: zone.known; anchors.right: parent.right; anchors.rightMargin: Tokens.px(64); y: Tokens.px(2); text: zone.day ? "󰖙" : "󰖔"; font.family: Theme.icon; color: zone.day ? Theme.bright : Theme.dim }
                    }
                }
            }
        }

        SubPanel {
            id: media
            width: parent.width
            height: Math.max(implicitHeight, root.colHeight - sys.implicitHeight - world.implicitHeight - 2 * left.spacing)
            title: "MEDIA"
            sign: Theme.sign.audio
            headerRight: Txt { role: "caption"; text: Media.player ? (Media.playing ? "PLAYING" : "PAUSED") : "IDLE" }

            Column {
                width: parent.width
                spacing: Tokens.s4
                Row {
                    visible: Media.player !== null
                    spacing: Tokens.s5
                    Cover { width: Tokens.px(64); height: width }
                    Column {
                        width: media.width - 2 * media.pad - Tokens.px(64) - Tokens.s5
                        spacing: Tokens.s2
                        Txt { width: parent.width; font.bold: true; elide: Text.ElideRight; text: Redact.mask(Media.plain(Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : "")) }
                        Txt { width: parent.width; role: "caption"; elide: Text.ElideRight; text: Redact.mask(Media.plain(Media.player ? (Media.player.trackArtist || "") : "")) }
                        Meter {
                            width: parent.width
                            stretch: true
                            count: 20
                            thickness: 3
                            color: Theme.sign.audio
                            value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                        }
                    }
                }
                MediaControls { visible: Media.player !== null }
                Txt { visible: Media.player === null; role: "caption"; text: "NOTHING PLAYING" }
            }
        }
    }

    // ---- centre: the chronometer, then the time codes
    Column {
        id: centre
        width: root.dialSize + Tokens.px(40)
        spacing: Tokens.s5

        Item {
            width: parent.width
            height: root.dialSize

        Chrono {
            anchors.centerIn: parent
            width: root.dialSize
            height: root.dialSize
            now: root.now
            hoverZone: root.hoverZone
            zones: root.zones.map((z, i) => {
                const d = root.zoneDate(i);
                return { index: i, code: z.code, label: z.label, hours: d.getHours() + d.getMinutes() / 60, shift: root.dayShift(d), known: root.offsets[i + 1] !== null };
            }).filter(z => z.known)
        }
        }

        SubPanel {
            id: codesPanel
            width: parent.width
            height: Math.max(implicitHeight, root.colHeight - root.dialSize - centre.spacing)
            title: "TIME CODES"

            Grid {
                id: codes
                width: parent.width
                columns: 3
                rowSpacing: Tokens.s4
                Repeater {
                    model: [
                        { k: "12-HOUR", v: Qt.formatTime(root.now, "h:mm:ss AP") },
                        { k: "ISO 8601", v: Qt.formatDate(root.now, "yyyy-MM-dd") },
                        { k: "UNIX", v: String(Math.floor(root.now.getTime() / 1000)) },
                        { k: "WEEK", v: "W" + String(root.isoWeek(root.now)).padStart(2, "0") + " · Q" + (Math.floor(root.now.getMonth() / 3) + 1) },
                        { k: "DAY", v: root.dayOfYear + " / " + root.daysInYear },
                        { k: "YEAR", v: Math.floor(root.dayOfYear / root.daysInYear * 100) + "% DONE" }
                    ]
                    Column {
                        required property var modelData
                        width: codes.width / 3
                        spacing: Tokens.s1
                        Txt { role: "caption"; text: parent.modelData.k }
                        Txt { role: "value"; text: parent.modelData.v }
                    }
                }
            }
        }
    }

    // ---- right: the month, the weather
    Column {
        id: right
        width: Tokens.px(340)
        spacing: Tokens.s5

        SubPanel {
            id: cal
            width: parent.width
            title: Qt.formatDate(root.month, "MMMM yyyy").toUpperCase()
            headerRight: Repeater {
                model: [{ glyph: "‹", step: -1 }, { glyph: "›", step: 1 }]
                Txt {
                    required property var modelData
                    role: "value"
                    text: modelData.glyph
                    color: navArea.containsMouse ? Theme.accentHi : Theme.muted
                    MouseArea {
                        id: navArea
                        anchors.fill: parent
                        anchors.margins: -4
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: cal.shift(parent.modelData.step)
                    }
                }
            }

            readonly property int year: root.month.getFullYear()
            readonly property int mon: root.month.getMonth()
            // Monday-first, six weeks
            readonly property var cells: {
                const first = new Date(year, mon, 1);
                const offset = (first.getDay() + 6) % 7;
                return Array.from({ length: 42 }, (_, i) => new Date(year, mon, i - offset + 1));
            }
            function shift(n) {
                root.month = new Date(year, mon + n, 1);
            }

            // wheel to page, middle click for this month
            Item {
                width: grid.width
                height: grid.height

                Grid {
                    id: grid
                    columns: 7
                    readonly property real cell: Math.floor(cal.width - 2 * cal.pad) / 7

                    Repeater {
                        model: ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]
                        Item {
                            required property string modelData
                            width: grid.cell
                            height: Tokens.px(20)
                            Txt { anchors.centerIn: parent; role: "label"; text: parent.modelData; color: parent.modelData[0] === "S" ? Theme.dim : Theme.muted }
                        }
                    }
                    Repeater {
                        model: cal.cells
                        Item {
                            id: day
                            required property var modelData
                            readonly property bool inMonth: modelData.getMonth() === cal.mon
                            readonly property bool today: modelData.toDateString() === root.now.toDateString()
                            width: grid.cell
                            height: Tokens.px(28)

                            // today: corner brackets, like the workspace selection
                            Repeater {
                                model: day.today ? 4 : 0
                                Item {
                                    required property int index
                                    readonly property bool r: index % 2 === 1
                                    readonly property bool b: index > 1
                                    x: r ? day.width - 8 : 1
                                    y: b ? day.height - 8 : 1
                                    width: 7
                                    height: 7
                                    Rectangle { y: parent.b ? 6 : 0; width: 7; height: 1; color: Theme.accentHi }
                                    Rectangle { x: parent.r ? 6 : 0; width: 1; height: 7; color: Theme.accentHi }
                                }
                            }
                            Rectangle {
                                visible: day.today
                                anchors.fill: parent
                                anchors.margins: 3
                                color: Qt.alpha(Theme.accent, 0.16)
                            }
                            Txt {
                                anchors.centerIn: parent
                                role: "value"
                                font.bold: day.today
                                text: day.modelData.getDate()
                                color: day.today ? Theme.bright : day.inMonth ? Theme.fg : Theme.dim
                            }
                        }
                    }
                }

                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.MiddleButton
                    onClicked: root.month = new Date()
                    onWheel: w => cal.shift(w.angleDelta.y > 0 ? -1 : 1)
                }
            }
        }

        SubPanel {
            id: atmo
            width: parent.width
            height: Math.max(implicitHeight, root.colHeight - cal.implicitHeight - right.spacing)
            title: "ATMOSPHERE"
            sign: Theme.accentHi
            headerRight: Txt { role: "caption"; text: Redact.mask(Weather.place.toUpperCase()) }

            Column {
                width: parent.width
                spacing: Tokens.s4
                visible: Weather.ready

                Row {
                    spacing: Tokens.s5
                    Txt { anchors.verticalCenter: parent.verticalCenter; text: Weather.icon; font.family: Theme.icon; font.pixelSize: Tokens.px(38); color: Theme.accentHi }
                    Txt { anchors.verticalCenter: parent.verticalCenter; role: "display"; text: Math.round(Weather.temp) + "°" }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        Txt { role: "label"; color: Theme.accentHi; text: Weather.description.toUpperCase() }
                        Txt { role: "caption"; text: (Weather.daily.length ? "H " + Math.round(Weather.daily[0].max) + "°  L " + Math.round(Weather.daily[0].min) + "°" : "") }
                        Txt { role: "caption"; text: "FEELS " + Math.round(Weather.feels) + "°  ·  HUM " + Weather.humidity + "%" }
                    }
                }

                // the sun and the moon
                Item {
                    width: parent.width
                    height: Tokens.px(36)
                    visible: root.sunrise !== ""
                    Column {
                        Txt { role: "caption"; color: Theme.glitch; text: root.daylight ? "SUNSET IN" : "SUNRISE IN" }
                        Txt { role: "value"; text: Math.floor(root.toSun / 60) + "H " + String(root.toSun % 60).padStart(2, "0") + "M" }
                    }
                    Column {
                        anchors.horizontalCenter: parent.horizontalCenter
                        Txt { role: "caption"; text: "↑ " + root.sunrise }
                        Txt { role: "caption"; text: "↓ " + root.sunset }
                    }
                    Row {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Tokens.s3
                        Txt { anchors.verticalCenter: parent.verticalCenter; text: root.moon.glyph; font.family: Theme.icon; font.pixelSize: Tokens.px(20); color: Theme.accentHi }
                        Column {
                            Txt { role: "caption"; color: Theme.fg; text: root.moon.name }
                            Txt { role: "caption"; text: root.moon.lit + "% LIT" }
                        }
                    }
                }

                Row {
                    id: hours
                    width: parent.width
                    Repeater {
                        model: Weather.hourly.slice(1, 7)
                        Column {
                            required property var modelData
                            width: hours.width / 6
                            spacing: Tokens.s1
                            Txt { role: "caption"; text: parent.modelData.time; anchors.horizontalCenter: parent.horizontalCenter }
                            Txt { text: Weather.glyph(parent.modelData.code, parent.modelData.day); font.family: Theme.icon; color: Theme.accentHi; anchors.horizontalCenter: parent.horizontalCenter }
                            Txt { role: "caption"; color: Theme.fg; text: Math.round(parent.modelData.temp) + "°"; anchors.horizontalCenter: parent.horizontalCenter }
                        }
                    }
                }

                Repeater {
                    model: Weather.daily.slice(1, 5)
                    Item {
                        required property var modelData
                        width: parent.width
                        height: Tokens.px(20)
                        Txt { role: "caption"; anchors.verticalCenter: parent.verticalCenter; text: Qt.formatDate(new Date(parent.modelData.date + "T12:00"), "ddd").toUpperCase() }
                        Txt { x: Tokens.px(44); anchors.verticalCenter: parent.verticalCenter; text: Weather.glyph(parent.modelData.code, true); font.family: Theme.icon; color: Theme.accentHi }
                        Txt { x: Tokens.px(70); anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Weather.describe(parent.modelData.code).toUpperCase() }
                        Txt { anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: Theme.fg; text: Math.round(parent.modelData.max) + "° / " + Math.round(parent.modelData.min) + "°" }
                    }
                }
            }
            Txt {
                visible: !Weather.ready
                role: "caption"
                text: Weather.error !== "" ? Weather.error : Weather.city === "" ? "SET A CITY IN SETTINGS" : "LOADING…"
            }
        }
    }
}
