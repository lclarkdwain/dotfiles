// One lock screen: blurred wallpaper, network, vault, corner panels; shows nothing private
import QtQuick
import QtQuick.Effects
import Quickshell
import qs.services
import qs.theme

Item {
    id: root

    required property var auth
    required property var stats
    property bool preview: false
    property date now: new Date()
    property string armed: ""

    signal closePreview

    function pad(n) {
        return String(n).padStart(2, "0");
    }

    Timer {
        interval: 1000
        running: true
        repeat: true
        triggeredOnStart: true
        onTriggered: root.now = new Date()
    }

    Connections {
        target: root.auth
        function onKeyed() {
            plexus.shock(false);
            plexus.pulse();
            band.y = Math.random() * root.height * 0.8 + root.height * 0.1;
            band.height = 2 + Math.random() * 16;
            bandAnim.restart();
        }
        function onFailed() {
            plexus.shock(true);
            shake.restart();
        }
        function onStateChanged() {
            if (root.auth.granted) {
                plexus.flood();
                opener.restart();
            } else {
                opener.stop();
                root.opening = 0;
            }
        }
    }

    // the unlock, 0..1: the box turns green, branches flood to the edges, surge, then the screen fades off the wallpaper
    property real opening: 0

    NumberAnimation {
        id: opener
        target: root
        property: "opening"
        from: 0
        to: 1
        duration: 1500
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
            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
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
        visible: root.opening > 0.8
    }

    // everything that fades on unlock: blurred wallpaper, tint and content
    Item {
        id: face
        anchors.fill: parent
        opacity: 1 - Math.max(0, Math.min(1, (root.opening - 0.84) / 0.16))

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

            Plexus {
                id: plexus
                anchors.fill: parent
                auth: root.auth
                stats: root.stats
                origin: Qt.point(width / 2, height / 2)
                // the input box's end caps, 166 vault units either side of centre
                capL: Qt.point(width / 2 - 166 * vault.scale, height / 2)
                capR: Qt.point(width / 2 + 166 * vault.scale, height / 2)
                reach: 412 * vault.scale
                opening: root.opening
                live: root.auth.buffer.length > 0 || root.auth.busy || root.auth.granted
            }

            Vault {
                id: vault
                anchors.centerIn: parent
                scale: Math.min(root.height / 960, root.width / 1500)
                auth: root.auth
                stats: root.stats
                now: root.now
            }

            // the torn slice that crosses the screen on each keystroke
            Rectangle {
                id: band
                width: parent.width
                opacity: 0
                color: Qt.alpha(Theme.accent, 0.05)
                border.color: Qt.alpha(Theme.glitch, 0.3)
                border.width: 1
                NumberAnimation on opacity {
                    id: bandAnim
                    running: false
                    from: 1
                    to: 0
                    duration: 220
                }
            }

            Column {
                x: 56
                y: 46
                spacing: 8

                Text {
                    text: "OVERDRIVE"
                    color: Theme.glitch
                    font.family: Theme.text
                    font.weight: Font.DemiBold
                    font.pixelSize: 16
                    font.letterSpacing: 9
                }
                Text {
                    text: (root.preview ? "PREVIEW · NOT LOCKED" : "VAULT SEALED") + " · " + (root.auth.busy ? "HANDSHAKE" : root.auth.denied ? "INTRUSION LOGGED" : "LINK STABLE")
                    color: root.auth.denied ? Theme.alert : Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: 12
                    font.letterSpacing: 4
                }
            }

            Column {
                anchors.right: parent.right
                anchors.rightMargin: 56
                y: 40
                spacing: 6

                Repeater {
                    model: [["standby", "STANDBY", ["systemctl", "suspend"]], ["restart", "RESTART", ["systemctl", "reboot"]], ["halt", "SHUTDOWN", ["systemctl", "poweroff"]]]

                    MouseArea {
                        id: power
                        required property var modelData
                        readonly property bool on: root.armed === modelData[0]

                        anchors.right: parent.right
                        width: powerRow.implicitWidth
                        height: 44
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: {
                            if (on) {
                                root.armed = "";
                                if (!root.preview)
                                    Quickshell.execDetached(modelData[2]);
                            } else {
                                root.armed = modelData[0];
                                disarm.restart();
                            }
                        }

                        Row {
                            id: powerRow
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 12

                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: power.on ? "CONFIRM " + power.modelData[1] : power.modelData[1]
                                color: power.on ? Theme.alert : power.containsMouse ? Theme.accent : Theme.fgSoft
                                font.family: Theme.mono
                                font.pixelSize: 12
                                font.letterSpacing: 5
                            }
                            Rectangle {
                                anchors.verticalCenter: parent.verticalCenter
                                width: power.on ? 40 : 18
                                height: 1
                                color: power.on ? Theme.alert : Theme.dim
                                Behavior on width { NumberAnimation { duration: 200 } }
                            }
                            Rectangle {
                                anchors.verticalCenter: parent.verticalCenter
                                width: 7
                                height: 7
                                rotation: 45
                                color: power.on ? Theme.alert : "transparent"
                                border.color: power.on ? Theme.alert : Theme.dim
                            }
                        }
                    }
                }
            }

            Timer {
                id: disarm
                interval: 3000
                onTriggered: root.armed = ""
            }

            // weather and held messages; temperature and conditions only, never the place
            Column {
                x: 56
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 56
                spacing: 24

                Glass {
                    width: 250
                    height: 96
                    visible: Weather.ready

                    Column {
                        x: 18
                        y: 16
                        spacing: 4
                        Text {
                            text: "ATMOS"
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 12
                            font.letterSpacing: 4
                        }
                        Row {
                            spacing: 12
                            Text {
                                text: Math.round(Weather.temp) + "°"
                                color: Theme.accent
                                font.family: Theme.text
                                font.weight: Font.DemiBold
                                font.pixelSize: 34
                            }
                            Text {
                                anchors.baseline: parent.children[0].baseline
                                text: Weather.description
                                color: Theme.fgSoft
                                font.family: Theme.ui
                                font.weight: Font.DemiBold
                                font.pixelSize: 17
                            }
                        }
                    }
                }

                Row {
                    x: 18
                    spacing: 12
                    Text {
                        text: root.pad(root.stats.held)
                        color: root.stats.held > 0 ? Theme.accent : Theme.muted
                        font.family: Theme.text
                        font.weight: Font.DemiBold
                        font.pixelSize: 28
                    }
                    Text {
                        anchors.baseline: parent.children[0].baseline
                        text: "MESSAGES HELD · SEALED"
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 12
                        font.letterSpacing: 3
                    }
                }
            }

            // what the outer ring and the network mean, with the live numbers
            Glass {
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                anchors.margins: 56
                width: 270
                height: legend.implicitHeight + 32

                Column {
                    id: legend
                    x: 18
                    y: 16
                    width: parent.width - 36
                    spacing: 10

                    Text {
                        readonly property int secs: Math.floor((root.now.getTime() - root.stats.lockedAt) / 1000)
                        text: "SINCE LOCK · " + root.pad(Math.floor(secs / 3600)) + ":" + root.pad(Math.floor(secs / 60) % 60) + ":" + root.pad(secs % 60)
                        color: Theme.glitch
                        font.family: Theme.mono
                        font.pixelSize: 12
                        font.letterSpacing: 4
                    }
                    LegendRow {
                        label: "CPU RING"
                        value: SysStats.cpu + "%"
                        swatch: Theme.accent
                    }
                    LegendRow {
                        label: "NET RING"
                        value: ((Telemetry.rxRate + Telemetry.txRate) / 1e6).toFixed(1) + " MB/s"
                        swatch: Theme.glitch
                        dotted: true
                    }
                    Text {
                        text: "LINKS = CPU · PACKETS = NET"
                        color: Theme.dim
                        font.family: Theme.mono
                        font.pixelSize: 11
                        font.letterSpacing: 2
                    }
                }
            }

            // media controls under the vault; no titles, only the transport
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 8
                spacing: 4
                visible: Media.player !== null

                Repeater {
                    model: [["‹‹", "previous"], [Media.playing ? "PAUSE" : "PLAY", "toggle"], ["››", "next"]]

                    MouseArea {
                        id: mediaBtn
                        required property var modelData
                        width: Math.max(44, mediaLabel.implicitWidth + 16)
                        height: 44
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

                        Text {
                            id: mediaLabel
                            anchors.centerIn: parent
                            text: mediaBtn.modelData[0]
                            color: mediaBtn.containsMouse ? Theme.accent : mediaBtn.modelData[1] === "toggle" ? Theme.fg : Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 12
                            font.letterSpacing: 3
                        }
                    }
                }
            }
        }
    }

    component Glass: Rectangle {
        color: Qt.alpha(Theme.surface, 0.42)
        border.color: Theme.line
        border.width: 1
    }

    component LegendRow: Item {
        property string label
        property string value
        property color swatch
        property bool dotted: false

        width: parent.width
        height: 16

        Row {
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 14
                height: 2
                color: parent.parent.dotted ? "transparent" : parent.parent.swatch
                border.color: parent.parent.swatch
                border.width: parent.parent.dotted ? 1 : 0
            }
            Text {
                text: parent.parent.label
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 2
            }
        }
        Text {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: parent.value
            color: Theme.fg
            font.family: Theme.mono
            font.pixelSize: 12
        }
    }
}
