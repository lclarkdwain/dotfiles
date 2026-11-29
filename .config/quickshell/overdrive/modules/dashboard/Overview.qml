// Dashboard overview: who and when, the month, weather, media and live meters
import QtQuick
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

    Row {
        anchors.fill: parent
        spacing: 12

        // ---- left: user, clock, weather
        Column {
            width: 270
            height: parent.height
            spacing: 12

            Card {
                width: parent.width
                height: 92
                title: "USER"

                Row {
                    spacing: 12

                    Rectangle {
                        width: 46
                        height: 46
                        color: Theme.accent

                        Text {
                            anchors.centerIn: parent
                            text: Telemetry.user.slice(0, 2).toUpperCase()
                            color: Theme.bg
                            font.family: Theme.ui
                            font.pixelSize: 20
                            font.bold: true
                        }
                    }

                    Column {
                        width: parent.parent.width - 58
                        spacing: 2

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Telemetry.user.toUpperCase() + "  @ " + Telemetry.host.toUpperCase()
                            color: Theme.fg
                            font.family: Theme.ui
                            font.pixelSize: 15
                            font.bold: true
                            font.letterSpacing: 1
                        }
                        Note { text: "UPTIME  " + Telemetry.uptime }
                        Note { text: "KERNEL  " + Telemetry.kernel }
                    }
                }
            }

            Card {
                width: parent.width
                height: 128
                title: "TIME"

                Column {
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
                width: parent.width
                height: parent.height - 92 - 128 - 24
                title: "WEATHER"
                note: Weather.place.toUpperCase()

                Row {
                    visible: Weather.ready
                    spacing: 14

                    Text {
                        text: Weather.icon
                        color: Theme.accentHi
                        font.family: Theme.mono
                        font.pixelSize: 46
                    }

                    Column {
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

                Note {
                    visible: !Weather.ready
                    width: parent.width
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

            width: 320
            height: parent.height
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
                            font.family: Theme.mono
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

            Grid {
                id: grid
                columns: 7
                columnSpacing: 4
                rowSpacing: 4

                Repeater {
                    model: ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]

                    Text {
                        required property string modelData
                        width: 38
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
                        required property var modelData
                        readonly property bool inMonth: modelData.getMonth() === calendar.month
                        readonly property bool today: modelData.toDateString() === clock.date.toDateString()

                        width: 38
                        height: 36
                        color: today ? Theme.accent : "transparent"
                        border.color: today ? Theme.accent : inMonth ? Theme.line : "transparent"

                        Text {
                            anchors.centerIn: parent
                            text: parent.modelData.getDate()
                            color: parent.today ? Theme.bg : parent.inMonth ? Theme.fg : Theme.dim
                            font.family: Theme.mono
                            font.pixelSize: 13
                            font.bold: parent.today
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
        Column {
            width: parent.width - 270 - 320 - 24
            height: parent.height
            spacing: 12

            Card {
                width: parent.width
                height: 150
                title: "MEDIA"
                note: Media.player ? (Media.playing ? "PLAYING" : "PAUSED") : ""

                Row {
                    visible: Media.player !== null
                    spacing: 12

                    Cover {
                        width: 92
                        height: 92
                    }

                    Column {
                        width: parent.parent.width - 104
                        spacing: 4

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : ""
                            color: Theme.bright
                            font.family: Theme.text
                            font.pixelSize: 15
                            font.weight: Font.DemiBold
                        }

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: Media.player ? (Media.player.trackArtist || "") : ""
                            color: Theme.muted
                            font.family: Theme.text
                            font.pixelSize: 12
                        }

                        Seg {
                            count: 22
                            value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                            on: Theme.accent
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
                    text: "NOTHING PLAYING"
                }
            }

            Card {
                width: parent.width
                height: parent.height - 150 - 12
                title: "SYSTEM"

                Row {
                    anchors.horizontalCenter: parent.horizontalCenter
                    anchors.bottom: parent.bottom
                    spacing: 18

                    Gauge { label: "CPU"; value: SysStats.cpu; hot: SysStats.cpu > 85 }
                    Gauge {
                        label: "GPU"
                        value: Gpu.sleeping ? 0 : Gpu.load
                        text: !Gpu.present ? "--" : Gpu.sleeping ? "ZZ" : Gpu.load
                        hot: Gpu.load > 90
                    }
                    Gauge { label: "MEM"; value: SysStats.mem; hot: SysStats.mem > 85 }
                    Gauge { label: "DSK"; value: Telemetry.disk; hot: Telemetry.disk > 90 }
                    Gauge {
                        label: "TMP"
                        value: SysStats.cpuTemp
                        text: SysStats.cpuTemp + "°"
                        hot: SysStats.cpuTemp > 85
                        on: Theme.warn
                    }
                }
            }
        }
    }
}
