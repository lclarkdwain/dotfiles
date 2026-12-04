// Dashboard overview: who and when, the month, weather, media and live meters
import QtQuick
import QtQuick.Layouts
import Quickshell
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    property date shown: new Date()

    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }

    RowLayout {
        anchors.fill: parent
        spacing: 12

        // ---- left: user, clock, weather
        ColumnLayout {
            Layout.preferredWidth: 270
            Layout.fillHeight: true
            spacing: 12

            Card {
                Layout.fillWidth: true
                Layout.preferredHeight: 92
                title: "USER"

                RowLayout {
                    anchors.fill: parent
                    spacing: 12

                    Rectangle {
                        Layout.preferredWidth: 46
                        Layout.preferredHeight: 46
                        Layout.alignment: Qt.AlignTop
                        color: Theme.surface
                        border.color: Theme.accent

                        Neon {
                            anchors.fill: parent
                            lit: true
                            color: Theme.accent

                            Text {
                                anchors.centerIn: parent
                                text: Telemetry.user.slice(0, 2).toUpperCase()
                                color: Theme.accent
                                font.family: Theme.text
                                font.pixelSize: 20
                                font.bold: true
                            }
                        }
                    }

                    Column {
                        Layout.fillWidth: true
                        Layout.alignment: Qt.AlignTop
                        spacing: 2

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Telemetry.user.toUpperCase() + "  @ " + Telemetry.host.toUpperCase()
                            color: Theme.fg
                            font.family: Theme.ui
                            font.pixelSize: 15

                            Redacted {}
                            font.bold: true
                            font.letterSpacing: 1
                        }
                        Note { width: parent.width; text: "UPTIME  " + Telemetry.uptime }
                        Note { width: parent.width; text: "KERNEL  " + Telemetry.kernel }
                    }
                }
            }

            Card {
                Layout.fillWidth: true
                Layout.preferredHeight: 128
                title: "TIME"

                Column {
                    width: parent.width
                    spacing: 0

                    Text {
                        text: Qt.formatDateTime(clock.date, Config.timeFormat)
                        color: Theme.bright
                        font.family: Theme.ui
                        font.pixelSize: 52
                        font.bold: true
                        font.letterSpacing: 2
                    }

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        text: Qt.formatDateTime(clock.date, "dddd  dd MMMM yyyy").toUpperCase()
                        color: Theme.accentHi
                        font.family: Theme.ui
                        font.pixelSize: 13
                        font.bold: true
                        font.letterSpacing: 1
                    }
                }
            }

            Card {
                Layout.fillWidth: true
                Layout.fillHeight: true
                title: "WEATHER"
                note: Redact.mask(Weather.place.toUpperCase())

                // now, centred in the space above; the next hours along the bottom
                ColumnLayout {
                    visible: Weather.ready
                    anchors.fill: parent
                    spacing: 8

                    Row {
                        Layout.fillHeight: true
                        spacing: 14

                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: Weather.icon
                            color: Theme.accentHi
                            font.family: Theme.icon
                            font.pixelSize: 30
                        }

                        Column {
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 2

                            Text {
                                text: Math.round(Weather.temp) + Weather.unit
                                color: Theme.fg
                                font.family: Theme.ui
                                font.pixelSize: 28
                                font.bold: true
                            }
                            Note { text: Weather.description }
                            Note {
                                visible: Weather.daily.length > 0
                                text: Weather.daily.length ? "H " + Math.round(Weather.daily[0].max) + "°  L " + Math.round(Weather.daily[0].min) + "°" : ""
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredHeight: 1
                        color: Theme.line
                    }

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 0

                        Repeater {
                            // hour 0 is the current one, already shown above
                            model: Weather.hourly.slice(1, 5)

                            Column {
                                required property var modelData
                                Layout.fillWidth: true
                                Layout.preferredWidth: 1
                                spacing: 3

                                Note {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: parent.modelData.time
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: Weather.glyph(parent.modelData.code, parent.modelData.day)
                                    color: Theme.accentHi
                                    font.family: Theme.icon
                                    font.pixelSize: 16
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: Math.round(parent.modelData.temp) + "°"
                                    color: Theme.fg
                                    font.family: Theme.mono
                                    font.pixelSize: 12
                                    font.bold: true
                                }
                            }
                        }
                    }
                }

                Note {
                    visible: !Weather.ready
                    width: parent.width
                    anchors.verticalCenter: parent.verticalCenter
                    wrapMode: Text.Wrap
                    text: Weather.error !== "" ? Weather.error : Weather.city === "" ? "SET A CITY IN SETTINGS" : "LOADING..."
                }
            }
        }

        // ---- middle: month calendar
        Card {
            id: calendar

            readonly property int year: root.shown.getFullYear()
            readonly property int month: root.shown.getMonth()
            // Monday-first grid of 42 cells
            readonly property var cells: {
                const first = new Date(year, month, 1);
                const offset = (first.getDay() + 6) % 7;
                return Array.from({ length: 42 }, (_, i) => new Date(year, month, i - offset + 1));
            }

            function shift(n) {
                root.shown = new Date(year, month + n, 1);
            }

            Layout.fillWidth: true
            Layout.preferredWidth: 320
            Layout.fillHeight: true
            title: Qt.formatDate(root.shown, "MMMM yyyy").toUpperCase()

            Row {
                anchors.right: parent.right
                y: -22
                spacing: 4

                Repeater {
                    model: [{ glyph: "‹", step: -1 }, { glyph: "›", step: 1 }]

                    Rectangle {
                        required property var modelData
                        width: 22
                        height: 18
                        color: navArea.containsMouse ? Qt.alpha(Theme.accent, 0.2) : "transparent"
                        border.color: Theme.line

                        Text {
                            anchors.centerIn: parent
                            text: parent.modelData.glyph
                            color: Theme.accentHi
                            font.family: Theme.icon
                            font.pixelSize: 14
                        }

                        MouseArea {
                            id: navArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: calendar.shift(parent.modelData.step)
                        }
                    }
                }
            }

            // day cells share the card's width and height
            GridLayout {
                id: grid
                anchors.fill: parent
                columns: 7
                columnSpacing: 4
                rowSpacing: 4

                Repeater {
                    model: ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]

                    Text {
                        required property string modelData
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        horizontalAlignment: Text.AlignHCenter
                        text: modelData
                        color: modelData === "SA" || modelData === "SU" ? Theme.dim : Theme.muted
                        font.family: Theme.ui
                        font.pixelSize: 11
                        font.bold: true
                        font.letterSpacing: 1
                    }
                }

                Repeater {
                    model: calendar.cells

                    Rectangle {
                        id: day

                        required property var modelData
                        readonly property bool inMonth: modelData.getMonth() === calendar.month
                        readonly property bool today: modelData.toDateString() === clock.date.toDateString()

                        Layout.fillWidth: true
                        Layout.fillHeight: true
                        Layout.preferredWidth: 1
                        Layout.preferredHeight: 1
                        color: today ? Theme.surface : "transparent"
                        border.color: today ? Theme.accent : inMonth ? Theme.line : "transparent"

                        Neon {
                            anchors.fill: parent
                            lit: day.today
                            color: Theme.accent
                            dimmed: 1

                            Text {
                                anchors.centerIn: parent
                                text: day.modelData ? day.modelData.getDate() : ""
                                color: day.today ? Theme.bright : day.inMonth ? Theme.fg : Theme.dim
                                font.family: Theme.mono
                                font.pixelSize: 13
                            }
                        }
                    }
                }
            }

            MouseArea {
                anchors.fill: grid
                acceptedButtons: Qt.MiddleButton
                onClicked: root.shown = new Date()
                onWheel: w => calendar.shift(w.angleDelta.y > 0 ? -1 : 1)
            }
        }

        // ---- right: media and meters
        ColumnLayout {
            Layout.fillWidth: true
            Layout.preferredWidth: 380
            Layout.fillHeight: true
            spacing: 12

            Card {
                Layout.fillWidth: true
                Layout.preferredHeight: 150
                title: "MEDIA"
                note: Media.player ? (Media.playing ? "PLAYING" : "PAUSED") : ""

                RowLayout {
                    visible: Media.player !== null
                    anchors.fill: parent
                    spacing: 12

                    Cover {
                        Layout.preferredWidth: 92
                        Layout.preferredHeight: 92
                        Layout.alignment: Qt.AlignTop
                    }

                    Column {
                        Layout.fillWidth: true
                        Layout.alignment: Qt.AlignTop
                        spacing: 4

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Media.plain(Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : "")
                            textFormat: Text.PlainText
                            color: Theme.bright
                            font.family: Theme.text
                            font.pixelSize: 15
                            font.weight: Font.DemiBold
                        }

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Media.plain(Media.player ? (Media.player.trackArtist || "") : "")
                            color: Theme.muted
                            font.family: Theme.text
                            font.pixelSize: 12
                        }

                        Seg {
                            width: parent.width
                            stretch: true
                            count: 22
                            value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                            on: Theme.sign.audio
                        }

                        MediaControls {
                            spacing: 6
                            buttonWidth: 34
                            buttonHeight: 26
                            glyphSize: 14
                        }
                    }
                }

                Note {
                    visible: Media.player === null
                    anchors.centerIn: parent
                    text: "NOTHING PLAYING"
                }
            }

            Card {
                Layout.fillWidth: true
                Layout.fillHeight: true
                title: "SYSTEM"

                // gauges spread evenly across the card with spacers, centred top to bottom
                RowLayout {
                    anchors.fill: parent
                    spacing: 0

                    Item { Layout.fillWidth: true }
                    Gauge { label: "CPU"; value: SysStats.cpu; hot: SysStats.cpu > 85; on: Theme.sign.system }
                    Item { Layout.fillWidth: true }
                    Gauge {
                        label: "GPU"
                        value: Gpu.sleeping ? 0 : Gpu.load
                        text: !Gpu.present ? "--" : Gpu.sleeping ? "ZZ" : Gpu.load
                        hot: Gpu.load > 90
                        on: Theme.sign.system
                    }
                    Item { Layout.fillWidth: true }
                    Gauge { label: "MEM"; value: SysStats.mem; hot: SysStats.mem > 85; on: Theme.sign.memory }
                    Item { Layout.fillWidth: true }
                    Gauge { label: "DSK"; value: Telemetry.disk; hot: Telemetry.disk > 90; on: Theme.sign.system }
                    Item { Layout.fillWidth: true }
                    Gauge {
                        label: "TMP"
                        value: SysStats.cpuTemp
                        text: SysStats.cpuTemp + "°"
                        hot: SysStats.cpuTemp > 85
                        on: Theme.sign.system
                    }
                    Item { Layout.fillWidth: true }
                }
            }
        }
    }
}
