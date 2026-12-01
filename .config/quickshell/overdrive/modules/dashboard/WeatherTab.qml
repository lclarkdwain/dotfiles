// Dashboard weather tab: current conditions, the next 12 hours and 7 days
import QtQuick
import QtQuick.Layouts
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

    RowLayout {
        visible: Weather.ready
        anchors.fill: parent
        spacing: 12

        Card {
            Layout.preferredWidth: 300
            Layout.fillHeight: true
            title: Weather.place.toUpperCase()
            note: "NOW"

            Column {
                width: parent.width
                anchors.verticalCenter: parent.verticalCenter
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

                Note {
                    text: "FEELS LIKE  " + Math.round(Weather.feels) + Weather.unit
                    color: Math.round(Weather.feels) > Math.round(Weather.temp) ? Theme.glitch : Theme.muted
                }
                Note { text: "HUMIDITY    " + Weather.humidity + "%" }
                Note { text: "WIND        " + Math.round(Weather.wind) + (Weather.fahrenheit ? " MPH" : " KM/H") }

                Item { width: 1; height: 6; visible: Weather.area !== "" }

                Note {
                    visible: Weather.area !== ""
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: Weather.area.toUpperCase()
                }
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 12

            Card {
                Layout.fillWidth: true
                Layout.preferredHeight: 136
                title: "NEXT 12 HOURS"

                RowLayout {
                    anchors.fill: parent
                    spacing: 0

                    Repeater {
                        model: Weather.hourly

                        // equal preferred widths make every hour take the same share
                        Column {
                            required property var modelData
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            Layout.alignment: Qt.AlignVCenter
                            spacing: 4

                            Note {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: parent.modelData.time
                            }

                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: Weather.glyph(parent.modelData.code, parent.modelData.day)
                                color: Theme.accentHi
                                font.family: Theme.mono
                                font.pixelSize: 22
                            }

                            // the hottest hour in coral
                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: Math.round(parent.modelData.temp) + "°"
                                color: Math.round(parent.modelData.temp) === Math.round(Math.max(...Weather.hourly.map(h => h.temp))) ? Theme.glitch : Theme.fg
                                font.family: Theme.mono
                                font.pixelSize: 13
                                font.bold: true
                            }
                        }
                    }
                }
            }

            Card {
                Layout.fillWidth: true
                Layout.fillHeight: true
                title: "7 DAYS"

                ColumnLayout {
                    anchors.fill: parent
                    spacing: 0

                    Repeater {
                        model: Weather.daily

                        // rows share the card's height so the list fills it
                        RowLayout {
                            id: day

                            required property var modelData
                            required property int index
                            readonly property real span: Math.max(1, root.weekMax - root.weekMin)

                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            spacing: 14

                            Text {
                                Layout.preferredWidth: 46
                                text: day.modelData.date === root.today ? "TODAY" : root.days[root.weekday(day.modelData.date)]
                                color: day.modelData.date === root.today ? Theme.accentHi : Theme.muted
                                font.family: Theme.ui
                                font.pixelSize: 12
                                font.bold: true
                                font.letterSpacing: 1
                            }

                            Text {
                                Layout.preferredWidth: 26
                                text: Weather.glyph(day.modelData.code, true)
                                color: Theme.accentHi
                                font.family: Theme.mono
                                font.pixelSize: 18
                            }

                            Text {
                                Layout.preferredWidth: 40
                                horizontalAlignment: Text.AlignRight
                                text: Math.round(day.modelData.min) + "°"
                                color: Theme.accent
                                font.family: Theme.mono
                                font.pixelSize: 12
                            }

                            // the day's range placed on the week's range; takes the width left over
                            Item {
                                Layout.fillWidth: true
                                Layout.preferredHeight: 6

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
                                        GradientStop { position: 1; color: Theme.glitch }
                                    }
                                }
                            }

                            Text {
                                Layout.preferredWidth: 40
                                text: Math.round(day.modelData.max) + "°"
                                color: Theme.glitch
                                font.family: Theme.mono
                                font.pixelSize: 12
                                font.bold: true
                            }

                            Text {
                                Layout.preferredWidth: 110
                                elide: Text.ElideRight
                                text: Weather.describe(day.modelData.code)
                                color: Theme.muted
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
