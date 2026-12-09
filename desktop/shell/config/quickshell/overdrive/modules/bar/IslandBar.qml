// The bar as one circuit of islands: logo, workspaces and tray left; updates, clock and reboot centred over
// the audio visualiser; alerts, toggles that are on, media, CPU/MEM, NET, BT, VOL, BAT and power right. The
// groups are joined by layered wires, and network and disk activity travel the Spine edge to edge.
import QtQuick
import Quickshell
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    property var barScreen: null
    readonly property string screenName: barScreen ? barScreen.name : ""

    implicitHeight: 44

    SystemClock { id: clock; precision: SystemClock.Minutes }
    SystemClock { id: recClock; enabled: Recorder.recording; precision: SystemClock.Seconds }

    // Sensors feeds the Spine; Media's viewer count runs cava while either visualiser is on
    property bool counted: false
    function syncViewer() {
        const want = Config.bar.visualiser || Config.bar.visualiserBorders;
        if (want === counted)
            return;
        Media.viewers += want ? 1 : -1;
        counted = want;
    }
    Component.onCompleted: {
        Sensors.viewers += 1;
        syncViewer();
    }
    Component.onDestruction: {
        Sensors.viewers -= 1;
        if (counted)
            Media.viewers -= 1;
    }
    Connections {
        target: Config.bar
        function onVisualiserChanged() { root.syncViewer(); }
        function onVisualiserBordersChanged() { root.syncViewer(); }
    }

    // the long links: layered wires between the groups
    Trace { x0: left.x + left.width; x1: centre.x; y0: 6 + left.laneY; sign: Theme.accent }
    Trace { x0: centre.x + centre.width; x1: right.x; y0: 6 + right.laneY; sign: Theme.accent }

    // the right group's width without the track title, to tell whether the title fits
    readonly property real rightRest: {
        let w = 0;
        for (let i = 0; i < right.items.children.length; i++) {
            const k = right.items.children[i];
            if (k !== mediaIsland && k.visible)
                w += k.implicitWidth + right.spacing;
        }
        return w;
    }

    // every visible island in bar coordinates, left to right, for the signal path
    readonly property var islands: {
        const out = [];
        for (const bus of [left, centre, right])
            for (let i = 0; i < bus.items.children.length; i++) {
                const k = bus.items.children[i];
                if (k.visible && k.width > 0)
                    out.push({ x: bus.x + k.x, y: bus.y + k.y, w: k.width, h: k.height });
            }
        return out.sort((a, b) => a.x - b.x);
    }

    // the signal paths; their lights run in Bar's own lights window
    Spine {
        anchors.fill: parent
        islands: root.islands
        lights: false
    }

    readonly property real clockMid: centre.x + clockIsland.x + clockIsland.width / 2

    // the disk lane lights from the clock outward with the music's loudness
    LaneMeter {
        anchors.fill: parent
        lane: 41.5
        centre: root.clockMid
        level: Media.loud
        active: Config.bar.visualiserBorders && Media.playing && Media.levels.length > 0
    }

    GlitchVisualiser {
        visible: Config.bar.visualiser && Media.playing
        x: centre.x + clockIsland.x + clockIsland.width / 2 - width / 2
        y: 0
        width: clockIsland.width + 160
        height: 44
    }

    Bus {
        id: left
        x: 8
        y: 6

        Island {
            id: logoIsland
            interactive: true
            onClicked: Panels.toggleSystem()
            TornText { text: "OD//"; font.family: Theme.text; font.pixelSize: 17; font.bold: true; font.letterSpacing: 2; anchors.verticalCenter: parent.verticalCenter }
        }

        WsIsland {
            visible: Config.bar.workspaces
            barScreen: root.barScreen
            maxWidth: centre.x - left.x - logoIsland.width - left.spacing - (trayIsland.visible ? trayIsland.width + left.spacing : 0) - 60
        }

        Island {
            id: trayIsland
            visible: tray.visible
            pad: 2
            Tray { id: tray; barScreen: root.barScreen; slash: false; anchors.verticalCenter: parent.verticalCenter }
        }
    }

    Bus {
        id: centre
        x: Math.round((root.width - width) / 2)
        y: 6

        Island {
            visible: Config.bar.updates && Updates.total > 0
            interactive: true
            sign: Theme.warn
            attention: Updates.news > 0
            onClicked: Updates.update()
            Key { text: "UPD" } Value { text: Updates.total; color: Theme.warn }
        }

        ClockIsland {
            id: clockIsland
            interactive: true
            onClicked: {
                Panels.clockAt(clockIsland);
                Panels.toggleDash();
            }
            onHoveredChanged: Panels.hoverClock(root.screenName, hovered, clockIsland)
            Text { text: Qt.formatDateTime(clock.date, Config.timeFormat); color: Theme.bright; style: Text.Outline; styleColor: Theme.bg; font.family: Theme.ui; font.pixelSize: 20; font.bold: true; font.letterSpacing: 2; anchors.verticalCenter: parent.verticalCenter }
            Text { text: Qt.formatDateTime(clock.date, "ddd dd.MM").toUpperCase(); color: Theme.fg; style: Text.Outline; styleColor: Theme.bg; font.family: Theme.ui; font.pixelSize: 13; font.bold: true; font.letterSpacing: 1; anchors.verticalCenter: parent.verticalCenter }
        }

        Island {
            visible: Updates.reboot.length > 0
            interactive: true
            sign: Theme.alert
            onClicked: Panels.toggle("power")
            Key { text: "RST" } Value { text: Updates.reboot.length; color: Theme.alert }
        }
    }

    Bus {
        id: right
        x: root.width - width - 8
        y: 6

        // alerts: a click stops the recording or mutes the mic
        Island {
            visible: Recorder.recording || Privacy.mic || Privacy.screen
            sign: Recorder.recording ? Theme.alert : Theme.warn

            AlertSegment {
                visible: Recorder.recording
                onClicked: Recorder.run([])
                BarAlert { text: "REC " + Recorder.elapsed(recClock.date.getTime()); anchors.verticalCenter: parent.verticalCenter }
            }
            AlertDivider { visible: Recorder.recording && (Privacy.mic || Privacy.screen) }
            AlertSegment {
                visible: Privacy.mic
                onClicked: Audio.toggleMicMute()
                Key { text: Audio.micMuted ? "MIC OFF" : "MIC" }
                Value { width: Math.min(implicitWidth, 140); elide: Text.ElideRight; text: Privacy.micApps; color: Audio.micMuted ? Theme.dim : Theme.warn }
            }
            AlertDivider { visible: Privacy.mic && Privacy.screen }
            AlertSegment {
                visible: Privacy.screen
                Key { text: "SCREEN" }
                Value { text: "SHARED"; color: Theme.warn }
            }
        }

        // the track title; it drops out first when the right side would reach the centre
        Island {
            id: mediaIsland
            visible: Config.bar.media && Media.player !== null && root.width - 8 - root.rightRest - implicitWidth > centre.x + centre.width + 60
            interactive: true
            sign: Theme.sign.audio
            onClicked: Panels.toggleDash()
            Key { text: Media.playing ? "PLAY" : "PAUSE" }
            Text {
                width: Math.min(implicitWidth, 180)
                elide: Text.ElideRight
                text: Media.plain(Media.player ? (Media.player.trackTitle || Media.player.identity || "") : "")
                textFormat: Text.PlainText
                color: Theme.fg
                font.family: Theme.text
                font.pixelSize: 12
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Island {
            visible: Toggles.dnd || Toggles.keepAwake || Toggles.gameMode || Toggles.redact || Vpn.active !== null
            BarFlag { on: Toggles.dnd; text: "\u{f009b}"; color: Theme.warn; onTapped: Toggles.dnd = false }
            BarFlag { on: Toggles.keepAwake; text: "\u{f0176}"; onTapped: Toggles.keepAwake = false }
            BarFlag { on: Toggles.gameMode; text: "\u{f0297}"; onTapped: Toggles.gameMode = false }
            BarFlag { on: Toggles.redact; text: "\u{f0209}"; onTapped: Toggles.redact = false }
            BarFlag { on: Vpn.active !== null; text: "\u{f0582}"; color: Theme.sign.network }
        }

        Island {
            id: sysIsland
            visible: Config.bar.cpu || Config.bar.mem
            interactive: true
            sign: Theme.sign.system
            onClicked: {
                Panels.monitorAt(sysIsland);
                Panels.toggleMonitor();
            }
            onHoveredChanged: Panels.hoverMonitor(root.screenName, hovered, sysIsland)
            // CPU jumps about, so a quick gauge; memory moves slowly, so a fill that creeps across
            gauges: Config.bar.cpu ? [{ value: SysStats.cpu, color: Theme.sign.system, hot: SysStats.cpu > 85 }] : []
            fill: Config.bar.mem ? { value: SysStats.mem, color: Theme.sign.memory, hot: SysStats.mem > 85 } : null
            Key { visible: Config.bar.cpu; text: "CPU" } Value { visible: Config.bar.cpu; text: String(SysStats.cpu).padStart(2, " "); color: Theme.sign.system }
            Key { visible: Config.bar.mem; text: "MEM" } Value { visible: Config.bar.mem; text: String(SysStats.mem).padStart(2, " "); color: Theme.sign.memory }
        }

        Island {
            id: netIsland
            visible: Config.bar.net
            interactive: true
            sign: Theme.sign.network
            attention: !Net.online
            gauges: [{ value: Net.strength, color: Theme.sign.network }]
            onClicked: Panels.toggleFrom("net", netIsland)
            Key { text: "NET" }
            Value {
                text: Net.name.toUpperCase().slice(0, 12)
                Redacted { when: Net.wifi !== null; grow: true }
                color: Net.online ? Theme.sign.network : Theme.dim
            }
        }

        Island {
            id: btIsland
            visible: Config.bar.bt
            interactive: true
            sign: Theme.sign.network
            onClicked: Panels.toggleFrom("bt", btIsland)
            Key { text: "BT" } Value { text: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " DEV" : "ON"; color: Bt.enabled ? Theme.sign.network : Theme.dim }
        }

        Island {
            id: volIsland
            visible: Config.bar.vol
            interactive: true
            sign: Theme.sign.audio
            gauges: [{ value: Audio.muted ? 0 : Audio.volume, color: Theme.sign.audio }]
            onClicked: m => m.button === Qt.RightButton ? Audio.toggleMute() : Panels.toggleFrom("sound", volIsland)
            onWheeled: w => Audio.setVolume(Audio.volume + (w.angleDelta.y > 0 ? 5 : -5))
            Key { text: "VOL" } Value { text: (Audio.muted ? "--" : String(Audio.volume)).padStart(3, " "); color: Audio.muted ? Theme.dim : Theme.sign.audio }
        }

        Island {
            visible: Config.bar.bat && Battery.present
            sign: Battery.low ? Theme.alert : Theme.sign.power
            gauges: [{ value: Battery.percent, color: Battery.low ? Theme.alert : Theme.sign.power }]
            Key { text: "BAT"; color: Battery.low ? Theme.alert : Theme.muted } Value { text: Battery.percent + (Battery.charging ? "+" : ""); color: Battery.low ? Theme.alert : Theme.sign.power }
        }

        PowerIsland {
            interactive: true
            onClicked: Panels.toggle("power")
        }
    }
}
