// Dashboard performance tab: CPU, GPU, memory, network, storage and battery cards
import QtQuick
import QtQuick.Layouts
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    function rate(b) {
        return b >= 1048576 ? (b / 1048576).toFixed(1) + " MB/s" : (b / 1024).toFixed(1) + " KB/s";
    }

    // big number, small caption, used at the top of each card
    component Readout: Row {
        property string value
        property string caption
        property color tint: Theme.bright
        spacing: 8

        Text {
            text: parent.value
            color: parent.tint
            font.family: Theme.ui
            font.pixelSize: 30
            font.bold: true
        }

        Text {
            anchors.baseline: parent.children[0].baseline
            text: parent.caption
            color: Theme.muted
            font.family: Theme.ui
            font.pixelSize: 12
            font.bold: true
            font.letterSpacing: 1
        }
    }

    // six equal cards, three across
    GridLayout {
        anchors.fill: parent
        columns: 3
        columnSpacing: 12
        rowSpacing: 12

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "CPU"
            note: SysStats.cpuTemp + "°C"

            Readout { value: SysStats.cpu + "%"; caption: "LOAD"; tint: SysStats.cpu > 85 ? Theme.alert : Theme.bright }

            Graph {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: parent.height - 46
                values: SysStats.cpuHistory
            }
        }

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "GPU"
            note: Gpu.name.toUpperCase()

            Readout {
                value: !Gpu.present ? "--" : Gpu.sleeping ? "SLEEPING" : Gpu.load + "%"
                caption: Gpu.sleeping || !Gpu.present ? "" : Gpu.temp + "°C   " + (Gpu.memUsed / 1024).toFixed(1) + " / " + (Gpu.memTotal / 1024).toFixed(0) + " GB"
                tint: Gpu.sleeping ? Theme.muted : Theme.bright
            }

            Graph {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: parent.height - 46
                values: Gpu.history
                stroke: Theme.accentHi
            }
        }

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "MEMORY"
            note: SysStats.swapTotalGb > 0 ? "SWAP " + SysStats.swapUsedGb.toFixed(1) + " / " + SysStats.swapTotalGb.toFixed(0) + " GB" : ""

            Readout { value: SysStats.memUsedGb.toFixed(1); caption: "/ " + SysStats.memTotalGb.toFixed(0) + " GB   " + SysStats.mem + "%" }

            Graph {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: parent.height - 46
                values: SysStats.memHistory
                stroke: Theme.warn
                fill: Qt.alpha(Theme.warn, 0.12)
            }
        }

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "NETWORK"
            note: Net.name.toUpperCase().slice(0, 18)

            Row {
                spacing: 18

                Readout { value: "↓"; caption: root.rate(Telemetry.rxRate); tint: Theme.accentHi }
                Readout { value: "↑"; caption: root.rate(Telemetry.txRate); tint: Theme.warn }
            }

            Graph {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: parent.height - 46
                values: Telemetry.rxHistory
                max: 0
                stroke: Theme.accentHi
            }

            Graph {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: parent.height - 46
                values: Telemetry.txHistory
                max: 0
                stroke: Theme.warn
                fill: "transparent"
            }
        }

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "STORAGE"
            note: Telemetry.disk + "% /"

            Column {
                width: parent.width
                spacing: 7

                Readout {
                    value: Telemetry.diskUsed || "--"
                    caption: Telemetry.diskSize ? "/ " + Telemetry.diskSize + "   ON /" : ""
                    tint: Telemetry.disk > 90 ? Theme.alert : Theme.bright
                }

                Item { width: 1; height: 4 }

                Repeater {
                    model: Telemetry.storage.slice(0, 4)

                    Column {
                        id: mount

                        required property string modelData
                        // "target  used / size  pct%"
                        readonly property int pct: parseInt((modelData.match(/(\d+)%\s*$/) || [0, 0])[1])

                        width: parent.width
                        spacing: 2

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: mount.modelData
                            color: Theme.fg
                            font.family: Theme.mono
                            font.pixelSize: 10
                        }

                        Seg {
                            width: parent.width
                            stretch: true
                            count: 30
                            value: mount.pct
                            hot: mount.pct > 90
                        }
                    }
                }
            }
        }

        Card {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.preferredWidth: 1
            Layout.preferredHeight: 1
            title: "BATTERY"
            note: Battery.health > 0 ? "HEALTH " + Battery.health + "%" : ""
            edge: Battery.low ? Theme.alert : Theme.accent

            Column {
                visible: Battery.present
                width: parent.width
                spacing: 8

                Readout {
                    value: Battery.percent + "%"
                    caption: Battery.full ? "FULL" : Battery.charging ? "CHARGING" : "ON BATTERY"
                    tint: Battery.percent < 20 && !Battery.charging ? Theme.alert : Theme.bright
                }

                Seg {
                    width: parent.width
                    stretch: true
                    count: 30
                    value: Battery.percent
                    on: Battery.charging ? Theme.warn : Theme.accentHi
                    hot: Battery.percent < 20 && !Battery.charging
                }

                Note { text: (Battery.charging ? "FULL IN  " : "EMPTY IN  ") + Battery.duration(Battery.timeLeft) }
                Note { text: "DRAW  " + Battery.rate.toFixed(1) + " W" }
            }

            Note {
                visible: !Battery.present
                text: "NO BATTERY"
            }
        }
    }
}
