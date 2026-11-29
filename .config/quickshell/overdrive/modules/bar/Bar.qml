// Top bar: workspaces, windows and tray left, clock fixed at the centre, alerts and readouts right.
// When the right side overflows, low-priority plates fold into a +N plate; hovering it slides them back
// in place of the others.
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
    implicitHeight: 52
    exclusiveZone: 50
    color: "transparent"
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-bar"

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

    Item {
        id: strip

        anchors.top: parent.top
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.topMargin: 8
        anchors.leftMargin: 12
        anchors.rightMargin: 12
        height: 36

        Row {
            id: left
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8

            Plate {
                id: logo
                fill: Theme.accent
                stroke: Theme.accent
                pad: 16
                interactive: true
                onClicked: Panels.toggle("launcher")

                Text {
                    text: "OD//"
                    color: Theme.bg
                    font.family: Theme.ui
                    font.pixelSize: 16
                    font.bold: true
                    font.letterSpacing: 2
                    anchors.verticalCenter: parent.verticalCenter
                }
            }

            Workspaces {
                id: workspaces
                visible: Config.bar.workspaces
            }

            // whatever the logo, workspaces and tray leave before the clock
            Tasks {
                barScreen: bar.screen
                maxWidth: clockPlate.x - 8 - logo.width - 8 - (workspaces.visible ? workspaces.width + 8 : 0) - (tray.visible ? tray.width + 8 : 0)
            }

            Tray {
                id: tray
                barScreen: bar.screen
            }
        }

        Plate {
            id: clockPlate

            // hovering the clock drops the dashboard down; a click pins it open
            interactive: true
            onClicked: Panels.toggleDash(0)
            onHoveredChanged: Panels.hoverClock(bar.screen ? bar.screen.name : "", hovered)

            x: Math.round((parent.width - width) / 2)
            anchors.verticalCenter: parent.verticalCenter

            Text {
                text: Qt.formatDateTime(clock.date, Config.timeFormat)
                color: Theme.bright
                font.family: Theme.ui
                font.pixelSize: 20
                font.bold: true
                font.letterSpacing: 2
                anchors.verticalCenter: parent.verticalCenter
            }

            Text {
                text: Qt.formatDateTime(clock.date, "ddd dd.MM").toUpperCase()
                color: Theme.muted
                font.family: Theme.ui
                font.pixelSize: 13
                font.bold: true
                font.letterSpacing: 1
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Item {
            id: right

            readonly property int gap: 8
            readonly property int moreWidth: 52
            property bool open: false
            property bool pinned: false
            // true for the length of a swap, so plates glide only then and not on every width change
            property bool sliding: false
            // +N opens it; the pointer anywhere on the group keeps it open
            readonly property bool hovering: more.hovered || (open && zone.hovered)

            // left to right as they sit in the strip
            readonly property var slots: [alerts, media, updates, cpu, mem, vol, net, bt, bat, power]

            // which plates fit, and where they go, filling from the right edge. Unpinned plates fold into
            // +N first, pinned ones only if the bar still cannot fit. Open, the folded plates swap in for the
            // other foldable ones, displacing only as many as they need room for.
            readonly property var plan: {
                const wanted = slots.filter(s => s.wanted);
                const span = list => list.reduce((w, s) => w + s.implicitWidth, 0) + gap * Math.max(0, list.length - 1);
                const pinned = s => Config.pin[s.key] === true;
                const order = wanted.filter(s => s.rank > 0).sort((a, b) => (pinned(a) - pinned(b)) || (b.rank - a.rank));
                let shown = wanted;
                const folded = [];
                while (order.length > 0 && span(shown) + (folded.length > 0 ? moreWidth + gap : 0) > width) {
                    const s = order.shift();
                    folded.push(s);
                    shown = shown.filter(x => x !== s);
                }

                let swapped = wanted.filter(s => s.rank === 0 || folded.includes(s));
                const extra = folded.slice();
                while (extra.length > 0 && span(swapped) + moreWidth + gap > width) {
                    const s = extra.shift();
                    swapped = swapped.filter(x => x !== s);
                }
                // then keep as many of the others as still fit, pinned and most important first
                const keep = shown.filter(s => s.rank > 0).sort((a, b) => (pinned(b) - pinned(a)) || (a.rank - b.rank));
                for (const k of keep) {
                    const trial = wanted.filter(w => swapped.includes(w) || w === k);
                    if (span(trial) + moreWidth + gap <= width)
                        swapped = trial;
                }
                const page = folded.length > 0 && open ? swapped : shown;

                const xs = {};
                let x = width;
                for (const s of page.slice().reverse()) {
                    x -= s.implicitWidth;
                    xs[s.key] = x;
                    x -= gap;
                }
                const moreX = x - moreWidth;
                const shownX = width - span(shown) - gap - moreWidth;
                return {
                    xs: xs,
                    page: page.map(s => s.key),
                    hidden: folded.map(s => s.key),
                    off: wanted.length - page.length,
                    moreX: moreX,
                    // the hover zone starts at the leftmost +N spot of either page, so it holds still while sliding
                    zoneX: Math.min(moreX, shownX)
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

            // the group's strip, from +N to the edge
            Item {
                x: right.hidden.length > 0 ? right.plan.zoneX : right.width
                width: right.width - x
                height: right.height

                HoverHandler { id: zone }
            }

            // +N: how many plates are folded away; hover swaps them in, a click pins the swap
            Plate {
                id: more
                visible: right.hidden.length > 0
                x: right.plan.moreX
                width: right.moreWidth
                edge: right.open ? Theme.accentHi : Theme.accent
                interactive: true
                onClicked: {
                    right.pinned = !right.pinned;
                    right.open = right.pinned || right.hovering;
                }

                Behavior on x {
                    enabled: right.sliding
                    NumberAnimation { duration: 260; easing.type: Easing.OutCubic }
                }

                Value {
                    text: "+" + right.plan.off
                    color: right.open ? Theme.accentHi : Theme.muted
                }
            }

            // alerts: recording, mic in use, screen shared; one plate, never hidden
            BarSlot {
                id: alerts
                key: "alerts"
                wanted: Recorder.recording || Privacy.mic || Privacy.screen

                Plate {
                    edge: Recorder.recording ? Theme.alert : Theme.warn
                    stroke: Recorder.recording ? Theme.alert : Theme.warn

                    // a click stops the recording
                    AlertSegment {
                        visible: Recorder.recording
                        onClicked: Recorder.run([])

                        Rectangle {
                            width: 8
                            height: 8
                            radius: 4
                            color: Theme.alert
                            anchors.verticalCenter: parent.verticalCenter

                            SequentialAnimation on opacity {
                                running: Recorder.recording
                                loops: Animation.Infinite
                                NumberAnimation { to: 0.2; duration: 600 }
                                NumberAnimation { to: 1; duration: 600 }
                            }
                        }

                        Key { text: "REC" }
                        Value {
                            text: Recorder.elapsed(recClock.date.getTime())
                            color: Theme.alert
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
                    onClicked: Panels.toggleDash(1)

                    Key { text: Media.playing ? "PLAY" : "PAUSE" }

                    Text {
                        width: Math.min(implicitWidth, 180)
                        elide: Text.ElideRight
                        text: Media.player ? (Media.player.trackTitle || Media.player.identity || "") : ""
                        color: Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 12
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }

            BarSlot {
                id: updates
                key: "updates"
                rank: 5
                wanted: Config.bar.updates && Updates.total > 0

                Plate {
                    interactive: true
                    onClicked: Updates.update()

                    Key { text: "UPD" }
                    Value {
                        text: Updates.total
                        color: Theme.warn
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
                    Seg { value: SysStats.cpu; hot: SysStats.cpu > 85; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: SysStats.cpu; color: SysStats.cpu > 85 ? Theme.alert : Theme.accentHi }
                }
            }

            BarSlot {
                id: mem
                key: "mem"
                rank: 6
                wanted: Config.bar.mem

                Plate {
                    Key { text: "MEM" }
                    Seg { value: SysStats.mem; hot: SysStats.mem > 85; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: SysStats.mem; color: SysStats.mem > 85 ? Theme.alert : Theme.accentHi }
                }
            }

            BarSlot {
                id: vol
                key: "vol"
                wanted: Config.bar.vol

                Plate {
                    interactive: true
                    onClicked: m => m.button === Qt.RightButton ? Audio.toggleMute() : Panels.toggle("sound")
                    onWheeled: w => Audio.setVolume(Audio.volume + (w.angleDelta.y > 0 ? 5 : -5))

                    Key { text: "VOL" }
                    Seg { value: Audio.muted ? 0 : Audio.volume; anchors.verticalCenter: parent.verticalCenter }
                    Value { text: Audio.muted ? "--" : Audio.volume }
                }
            }

            BarSlot {
                id: net
                key: "net"
                rank: 1
                wanted: Config.bar.net

                Plate {
                    interactive: true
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
                                color: Net.strength > index * 25 ? Theme.accentHi : Theme.line
                            }
                        }
                    }

                    Value {
                        text: Net.name.toUpperCase().slice(0, 12)
                        color: Net.online ? Theme.accentHi : Theme.dim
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
                    onClicked: Panels.toggle("bt")

                    Key { text: "BT" }
                    Value {
                        text: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " DEV" : "ON"
                        color: Bt.enabled ? Theme.accentHi : Theme.dim
                    }
                }
            }

            BarSlot {
                id: bat
                key: "bat"
                wanted: Config.bar.bat && Battery.present

                Plate {
                    Key { text: "BAT" }
                    Seg {
                        value: Battery.percent
                        on: Battery.charging ? Theme.warn : Theme.accentHi
                        hot: Battery.low
                        anchors.verticalCenter: parent.verticalCenter
                    }
                    Value {
                        text: Battery.percent + (Battery.charging ? "+" : "")
                        color: Battery.low ? Theme.alert : Theme.accentHi
                    }
                }
            }

            BarSlot {
                id: power
                key: "power"

                Plate {
                    pad: 12
                    edge: Theme.alert
                    interactive: true
                    onClicked: Panels.toggle("power")

                    Text {
                        text: "⏻"
                        color: Theme.alert
                        font.family: Theme.mono
                        font.pixelSize: 16
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }
        }
    }
}
