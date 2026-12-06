// Top bar: workspaces, windows and tray left, update count and clock fixed at the centre, alerts and readouts
// right.
// When the right side overflows, low-priority plates fold into a +N plate beside the clock; hovering it
// deals them back in from the left. Readouts are padded to a fixed width so plates do not fold and unfold
// as numbers change.
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

PanelWindow {
    id: bar

    required property var modelData

    screen: modelData
    anchors.top: true
    anchors.left: true
    anchors.right: true
    implicitHeight: 44
    exclusiveZone: 44
    color: "transparent"
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-bar"

    // the waveform is showing, so the labels around it get a Halo
    readonly property bool waving: Config.bar.visualiser && Media.playing

    // in Media's viewer count while the visualiser is on, so cava runs whenever something plays
    property bool counted: false
    function syncViewer() {
        const want = Config.bar.visualiser;
        if (want === counted)
            return;
        Media.viewers += want ? 1 : -1;
        counted = want;
    }
    Component.onCompleted: syncViewer()
    Component.onDestruction: if (counted) Media.viewers -= 1

    Connections {
        target: Config.bar
        function onVisualiserChanged() { bar.syncViewer(); }
    }

    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }

    // ticks the recording time only while a recording runs
    SystemClock {
        id: recClock
        enabled: Recorder.recording
        precision: SystemClock.Seconds
    }

    Rectangle {
        anchors.fill: parent
        color: Qt.alpha(Theme.bg, 0.92)

        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: 1
            color: Theme.line
        }
    }

    Item {
        id: strip

        anchors.top: parent.top
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.topMargin: 4
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        height: 36

        Row {
            id: left
            anchors.verticalCenter: parent.verticalCenter
            spacing: 14

            Plate {
                id: logo
                pad: 12
                slash: false
                interactive: true
                onClicked: Panels.toggle("launcher")

                TornText {
                    text: "OD//"
                    font.family: Theme.text
                    font.pixelSize: 17
                    font.bold: true
                    font.letterSpacing: 2
                    anchors.verticalCenter: parent.verticalCenter
                }
            }

            Workspaces {
                id: workspaces
                barScreen: bar.screen
                visible: Config.bar.workspaces
            }

            // whatever the logo, workspaces and tray leave before the clock
            Tasks {
                barScreen: bar.screen
                maxWidth: (updatesPlate.visible ? updatesPlate.x : clockPlate.x) - 14 - logo.width - 14 - (workspaces.visible ? workspaces.width + 14 : 0) - (tray.visible ? tray.width + 14 : 0)
            }

            Tray {
                id: tray
                barScreen: bar.screen
            }
        }

        // pending updates, fixed beside the clock like +N on the other side; a click runs the update
        Plate {
            id: updatesPlate
            visible: Config.bar.updates && Updates.total > 0
            x: clockPlate.x - 14 - width
            anchors.verticalCenter: parent.verticalCenter
            interactive: true
            onClicked: Updates.update()

            Key {
                text: "UPD"
                layer.enabled: bar.waving
                layer.effect: Halo {}
            }
            Value {
                text: Updates.total
                color: Theme.warn
                layer.enabled: bar.waving
                layer.effect: Halo {}
            }
        }

        // a reboot is needed (kernel, boot-time settings, a service waiting for boot); a click opens the power menu
        Plate {
            id: rebootPlate
            visible: Updates.reboot.length > 0
            x: (updatesPlate.visible ? updatesPlate.x : clockPlate.x) - 14 - width
            anchors.verticalCenter: parent.verticalCenter
            interactive: true
            onClicked: Panels.toggle("power")

            Key {
                text: "RST"
                layer.enabled: bar.waving
                layer.effect: Halo {}
            }
            Value {
                text: Updates.reboot.length
                color: Theme.alert
                layer.enabled: bar.waving
                layer.effect: Halo {}
            }
        }

        // cava runs only while something plays
        GlitchVisualiser {
            visible: Config.bar.visualiser && Media.playing
            x: clockPlate.x + clockPlate.width / 2 - width / 2
            y: -4
            // wider than the clock group; its faint outer lobes pass behind the neighbouring labels
            width: clockPlate.width + 160
            height: 44
            z: -1
        }

        Plate {
            id: clockPlate

            // hovering the clock drops the dashboard down; a click pins it open
            interactive: true
            onClicked: Panels.toggleDash(0)
            onHoveredChanged: Panels.hoverClock(bar.screen ? bar.screen.name : "", hovered)

            x: Math.round((parent.width - width) / 2)
            anchors.verticalCenter: parent.verticalCenter

            // a dark outline keeps the time readable over the waveform behind it
            Text {
                text: Qt.formatDateTime(clock.date, Config.timeFormat)
                color: Theme.bright
                style: Text.Outline
                styleColor: Theme.bg
                layer.enabled: bar.waving
                layer.effect: Halo {}
                font.family: Theme.ui
                font.pixelSize: 20
                font.bold: true
                font.letterSpacing: 2
                anchors.verticalCenter: parent.verticalCenter
            }

            Text {
                text: Qt.formatDateTime(clock.date, "ddd dd.MM").toUpperCase()
                style: Text.Outline
                styleColor: Theme.bg
                layer.enabled: bar.waving
                layer.effect: Halo {}
                color: Theme.fg
                font.family: Theme.ui
                font.pixelSize: 13
                font.bold: true
                font.letterSpacing: 1
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Item {
            id: right

            readonly property int gap: 14
            readonly property int moreWidth: 52
            property bool open: false
            property bool pinned: false
            // true for the length of a swap, so plates glide only then and not on every width change
            property bool sliding: false
            // +N opens it; the pointer anywhere on the group keeps it open. The plates cover the zone's hover,
            // so their own hover counts too
            readonly property bool hovering: more.hovered || (open && (zone.hovered || slots.some(s => s.visible && s.children[0].hovered)))

            // left to right as they sit in the strip
            readonly property var slots: [alerts, media, cpu, mem, vol, net, bt, bat, power]

            // Volume, battery and power sit at the right edge; the rest flow left to right after +N. Closed, unpinned
            // plates fold into +N first (pinned ones only if the bar still cannot fit). Open, the folded plates
            // deal in from +N and the flow shifts right; the rightmost ones that no longer fit slide under the
            // volume plate and vanish.
            readonly property var plan: {
                const wanted = slots.filter(s => s.wanted);
                const tail = wanted.filter(s => s === vol || s === bat || s === power);
                const flow = wanted.filter(s => !tail.includes(s));
                const span = list => list.reduce((w, s) => w + s.implicitWidth, 0) + gap * Math.max(0, list.length - 1);
                const pinned = s => Config.pin[s.key] === true;
                const tailWidth = tail.length > 0 ? span(tail) + gap : 0;
                const fits = (list, withMore) => span(list) + (withMore ? moreWidth + gap : 0) + tailWidth <= width;

                const order = flow.filter(s => s.rank > 0).sort((a, b) => (pinned(a) - pinned(b)) || (b.rank - a.rank));
                let shown = flow;
                const folded = [];
                while (order.length > 0 && !fits(shown, folded.length > 0)) {
                    const s = order.shift();
                    folded.push(s);
                    shown = shown.filter(x => x !== s);
                }

                let opened = flow.filter(s => folded.includes(s)).concat(shown);
                while (!fits(opened, true)) {
                    const out = opened.filter(s => s.rank > 0);
                    const last = out.filter(s => !folded.includes(s) && !pinned(s)).pop() || out.filter(s => !folded.includes(s)).pop() || out.pop();
                    if (!last)
                        break;
                    opened = opened.filter(x => x !== last);
                }
                const isOpen = open && folded.length > 0;
                const page = isOpen ? opened : shown;

                const xs = {};
                let x = folded.length > 0 ? moreWidth + gap : 0;
                for (const s of page) {
                    xs[s.key] = x;
                    x += s.implicitWidth + gap;
                }
                let tx = width;
                for (const s of tail.slice().reverse()) {
                    tx -= s.implicitWidth;
                    xs[s.key] = tx;
                    tx -= gap;
                }
                // where off-page plates wait: folded ones under +N, pushed-out ones under the right-edge group
                const off = {};
                for (const s of flow)
                    if (!page.includes(s))
                        off[s.key] = isOpen && !folded.includes(s) ? tx + gap - s.implicitWidth : 0;

                return {
                    xs: xs,
                    off: off,
                    page: page.concat(tail).map(s => s.key),
                    hidden: folded.map(s => s.key),
                    count: flow.length - page.length
                };
            }
            readonly property var xs: plan.xs
            readonly property var page: plan.page
            readonly property var hidden: plan.hidden

            x: clockPlate.x + clockPlate.width + gap
            width: parent.width - x
            height: parent.height

            onHoveringChanged: {
                if (hovering && hidden.length > 0) {
                    closeTimer.stop();
                    open = true;
                } else if (!hovering) {
                    closeTimer.restart();
                }
            }
            onHiddenChanged: {
                if (hidden.length === 0) {
                    open = false;
                    pinned = false;
                }
            }
            onOpenChanged: {
                sliding = true;
                slideTimer.restart();
            }

            Timer {
                id: closeTimer
                interval: 300
                onTriggered: right.open = right.pinned
            }

            Timer {
                id: slideTimer
                interval: 320
                onTriggered: right.sliding = false
            }

            // the whole group, so the pointer can reach the plates that dealt in
            Item {
                x: right.hidden.length > 0 ? 0 : right.width
                width: right.width - x
                height: right.height

                HoverHandler { id: zone }
            }

            // +N: fixed beside the clock, counting the plates out of view; hover deals them in, a click pins it
            Plate {
                id: more
                visible: right.hidden.length > 0
                z: 2
                width: right.moreWidth
                edge: right.open ? Theme.accentHi : Theme.accent
                interactive: true
                onClicked: {
                    right.pinned = !right.pinned;
                    right.open = right.pinned || right.hovering;
                }

                Value {
                    text: "+" + right.plan.count
                    color: right.open ? Theme.accentHi : Theme.muted
                    layer.enabled: bar.waving
                    layer.effect: Halo {}
                }
            }

            // alerts: recording, mic in use, screen shared; one plate, never hidden
            BarSlot {
                id: alerts
                key: "alerts"
                wanted: Recorder.recording || Privacy.mic || Privacy.screen

                Plate {
                    edge: Recorder.recording ? Theme.alert : Theme.warn

                    // a click stops the recording
                    AlertSegment {
                        visible: Recorder.recording
                        onClicked: Recorder.run([])

                        BarAlert {
                            text: "REC " + Recorder.elapsed(recClock.date.getTime())
                            anchors.verticalCenter: parent.verticalCenter
                        }
                    }

                    AlertDivider { visible: Recorder.recording && (Privacy.mic || Privacy.screen) }

                    // a click mutes or unmutes the mic
                    AlertSegment {
                        visible: Privacy.mic
                        onClicked: Audio.toggleMicMute()

                        Key { text: Audio.micMuted ? "MIC OFF" : "MIC" }
                        Value {
                            width: Math.min(implicitWidth, 140)
                            elide: Text.ElideRight
                            text: Privacy.micApps
                            color: Audio.micMuted ? Theme.dim : Theme.warn
                        }
                    }

                    AlertDivider { visible: Privacy.mic && Privacy.screen }

                    AlertSegment {
                        visible: Privacy.screen

                        Key { text: "SCREEN" }
                        Value {
                            text: "SHARED"
                            color: Theme.warn
                        }
                    }
                }
            }

            BarSlot {
                id: media
                key: "media"
                rank: 4
                wanted: Config.bar.media && Media.player !== null

                Plate {
                    interactive: true
                    edge: Theme.sign.audio
                    onClicked: Panels.toggleDash(1)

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
            }

            BarSlot {
                id: cpu
                key: "cpu"
                rank: 7
                wanted: Config.bar.cpu

                Plate {
                    Key { text: "CPU" }
                    Seg { value: SysStats.cpu; on: Theme.sign.system; hot: SysStats.cpu > 85; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: String(SysStats.cpu).padStart(3, " "); color: SysStats.cpu > 85 ? Theme.warn : Theme.sign.system }
                }
            }

            BarSlot {
                id: mem
                key: "mem"
                rank: 6
                wanted: Config.bar.mem

                Plate {
                    Key { text: "MEM" }
                    Seg { value: SysStats.mem; on: Theme.sign.memory; hot: SysStats.mem > 85; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: String(SysStats.mem).padStart(3, " "); color: SysStats.mem > 85 ? Theme.warn : Theme.sign.memory }
                }
            }

            BarSlot {
                id: vol
                key: "vol"
                // above the plates sliding out under it
                z: 1
                wanted: Config.bar.vol

                Plate {
                    interactive: true
                    edge: Theme.sign.audio
                    onClicked: m => m.button === Qt.RightButton ? Audio.toggleMute() : Panels.toggle("sound")
                    onWheeled: w => Audio.setVolume(Audio.volume + (w.angleDelta.y > 0 ? 5 : -5))

                    Key { text: "VOL" }
                    Seg { value: Audio.muted ? 0 : Audio.volume; on: Theme.sign.audio; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: (Audio.muted ? "--" : String(Audio.volume)).padStart(3, " "); color: Audio.muted ? Theme.dim : Theme.sign.audio }
                }
            }

            BarSlot {
                id: net
                key: "net"
                rank: 1
                wanted: Config.bar.net

                Plate {
                    interactive: true
                    edge: Theme.sign.network
                    onClicked: Panels.toggle("net")

                    Key { text: "NET" }

                    Row {
                        spacing: 2
                        height: 14
                        anchors.verticalCenter: parent.verticalCenter

                        Repeater {
                            model: 4

                            Rectangle {
                                required property int index
                                width: 4
                                height: 5 + index * 3
                                anchors.bottom: parent.bottom
                                color: Net.strength > index * 25 ? Theme.sign.network : Theme.line
                            }
                        }
                    }

                    Value {
                        text: Net.name.toUpperCase().slice(0, 12)

                        Redacted { when: Net.wifi !== null; grow: true }
                        color: Net.online ? Theme.sign.network : Theme.dim
                    }
                }
            }

            BarSlot {
                id: bt
                key: "bt"
                rank: 2
                wanted: Config.bar.bt

                Plate {
                    interactive: true
                    edge: Theme.sign.network
                    onClicked: Panels.toggle("bt")

                    Key { text: "BT" }
                    Value {
                        text: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " DEV" : "ON"
                        color: Bt.enabled ? Theme.sign.network : Theme.dim
                    }
                }
            }

            BarSlot {
                id: bat
                key: "bat"
                z: 1
                wanted: Config.bar.bat && Battery.present

                Plate {
                    Key { text: "BAT" }
                    Seg {
                        value: Battery.percent
                        on: Theme.sign.power
                        hot: Battery.low
                        hotColor: Theme.alert
                        anchors.verticalCenter: parent.verticalCenter
                    }
                    Value {
                        visible: !Battery.low
                        text: (Battery.percent + (Battery.charging ? "+" : "")).padStart(4, " ")
                        color: Theme.sign.power
                    }
                    BarAlert {
                        visible: Battery.low
                        icon: "\U000f0083"
                        text: Battery.percent + "%"
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }

            BarSlot {
                id: power
                key: "power"
                z: 1

                Plate {
                    pad: 12
                    edge: Theme.alert
                    interactive: true
                    onClicked: Panels.toggle("power")

                    Text {
                        text: "⏻"
                        color: Theme.alert
                        font.family: Theme.icon
                        font.pixelSize: 16
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }
        }
    }
}
