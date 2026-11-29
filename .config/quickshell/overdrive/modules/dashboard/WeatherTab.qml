// Dashboard weather tab: current conditions, the next 12 hours and 7 days
import QtQuick
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    readonly property var days: ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"]

    // local date as "YYYY-MM-DD", to mark the forecast row that is today here
    readonly property string today: Qt.formatDate(new Date(), "yyyy-MM-dd")

    // "2026-11-30" -> 0..6, built from parts so no timezone shifts the day
    function weekday(iso) {
        const [y, m, d] = iso.split("-").map(Number);
        return new Date(y, m - 1, d).getDay();
    }
    // overall range of the week, for the min-max bars
    readonly property real weekMin: Weather.daily.length ? Math.min(...Weather.daily.map(d => d.min)) : 0
    readonly property real weekMax: Weather.daily.length ? Math.max(...Weather.daily.map(d => d.max)) : 1

    Note {
        visible: !Weather.ready
        anchors.centerIn: parent
        text: Weather.error !== "" ? Weather.error : Weather.city === "" ? "SET A CITY IN SETTINGS  (OR: qs -c overdrive ipc call weather setCity <city>)" : "LOADING..."
    }

    Row {
        visible: Weather.ready
        anchors.fill: parent
        spacing: 12

        Card {
            width: 300
            height: parent.height
            title: Weather.place.toUpperCase()
            note: "NOW"

            Column {
                spacing: 6

                Text {
                    text: Weather.icon
                    color: Theme.accentHi
                    font.family: Theme.mono
                    font.pixelSize: 110
                }

                Text {
                    text: Math.round(Weather.temp) + Weather.unit
                    color: Theme.bright
                    font.family: Theme.ui
                    font.pixelSize: 54
                    font.bold: true
                }

                Text {
                    text: Weather.description
                    color: Theme.accentHi
                    font.family: Theme.ui
                    font.pixelSize: 16
                    font.bold: true
                    font.letterSpacing: 2
                }

                Item { width: 1; height: 6 }

                Note { text: "FEELS LIKE  " + Math.round(Weather.feels) + Weather.unit }
                Note { text: "HUMIDITY    " + Weather.humidity + "%" }
                Note { text: "WIND        " + Math.round(Weather.wind) + (Weather.fahrenheit ? " MPH" : " KM/H") }
            }
        }

        Column {
            width: parent.width - 312
            height: parent.height
            spacing: 12

            Card {
                width: parent.width
                height: 136
                title: "NEXT 12 HOURS"

                Row {
                    spacing: 0

                    Repeater {
                        model: Weather.hourly

                        Column {
                            required property var modelData
                            width: (root.width - 312 - 28) / 12
                            spacing: 4

                            Note {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: parent.modelData.time
                            }

                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: Weather.glyph(parent.modelData.code, true)
                                color: Theme.accentHi
                                font.family: Theme.mono
                                font.pixelSize: 22
                            }

                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: Math.round(parent.modelData.temp) + "°"
                                color: Theme.fg
                                font.family: Theme.mono
                                font.pixelSize: 13
                                font.bold: true
                            }
                        }
                    }
                }
            }

            Card {
                width: parent.width
                height: parent.height - 136 - 12
                title: "7 DAYS"

                Column {
                    width: parent.width
                    spacing: 4

                    Repeater {
                        model: Weather.daily

                        Row {
                            id: day

                            required property var modelData
                            required property int index
                            readonly property real span: Math.max(1, root.weekMax - root.weekMin)

                            spacing: 14
                            height: 26

                            Text {
                                width: 46
                                anchors.verticalCenter: parent.verticalCenter
                                text: day.modelData.date === root.today ? "TODAY" : root.days[root.weekday(day.modelData.date)]
                                color: day.modelData.date === root.today ? Theme.accentHi : Theme.muted
                                font.family: Theme.ui
                                font.pixelSize: 12
                                font.bold: true
                                font.letterSpacing: 1
                            }

                            Text {
                                width: 26
                                anchors.verticalCenter: parent.verticalCenter
                                text: Weather.glyph(day.modelData.code, true)
                                color: Theme.accentHi
                                font.family: Theme.mono
                                font.pixelSize: 18
                            }

                            Text {
                                width: 40
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignRight
                                text: Math.round(day.modelData.min) + "°"
                                color: Theme.muted
                                font.family: Theme.mono
                                font.pixelSize: 12
                            }

                            // the day's range placed on the week's range
                            Item {
                                width: 260
                                height: 6
                                anchors.verticalCenter: parent.verticalCenter

                                Rectangle {
                                    anchors.fill: parent
                                    color: Theme.line
                                }

                                Rectangle {
                                    x: (day.modelData.min - root.weekMin) / day.span * parent.width
                                    width: Math.max(4, (day.modelData.max - day.modelData.min) / day.span * parent.width)
                                    height: parent.height
                                    gradient: Gradient {
                                        orientation: Gradient.Horizontal
                                        GradientStop { position: 0; color: Theme.accent }
                                        GradientStop { position: 1; color: Theme.warn }
                                    }
                                }
                            }

                            Text {
                                width: 40
                                anchors.verticalCenter: parent.verticalCenter
                                text: Math.round(day.modelData.max) + "°"
                                color: Theme.fg
                                font.family: Theme.mono
                                font.pixelSize: 12
                                font.bold: true
                            }

                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: Weather.describe(day.modelData.code)
                                color: Theme.dim
                                font.family: Theme.ui
                                font.pixelSize: 11
                                font.bold: true
                                font.letterSpacing: 1
                            }
                        }
                    }
                }
            }
        }
    }
}
