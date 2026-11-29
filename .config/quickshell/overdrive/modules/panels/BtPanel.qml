// Bluetooth drop-down: power and scan switches, known and nearby devices
import QtQuick
import Quickshell
import Quickshell.Bluetooth
import qs.components
import qs.services
import qs.theme

DropWindow {
    id: root

    readonly property var adapter: Bt.adapter
    readonly property var devices: adapter ? adapter.devices.values.slice().sort((a, b) => (b.connected - a.connected) || (b.paired - a.paired) || (a.name || "").localeCompare(b.name || "")).slice(0, 9) : []

    name: "bt"
    title: "BLUETOOTH"
    frameWidth: 420
    frameHeight: 130 + Math.max(1, devices.length) * 38
    onVisibleChanged: if (!visible && adapter && adapter.discovering) adapter.discovering = false

    headerRight: [
        Toggle {
            label: "SCAN"
            on: root.adapter !== null && root.adapter.discovering
            onToggled: if (root.adapter) root.adapter.discovering = !root.adapter.discovering
        },
        Toggle {
            label: "BT"
            on: Bt.enabled
            onToggled: if (root.adapter) root.adapter.enabled = !root.adapter.enabled
        }
    ]

    Column {
        width: parent.width
        spacing: 6

        Note {
            width: parent.width
            text: !root.adapter ? "NO ADAPTER" : !root.adapter.enabled ? "BLUETOOTH OFF" : root.adapter.discovering ? "SCANNING..." : root.devices.length + " DEVICES KNOWN"
        }

        Repeater {
            model: root.devices

            ListRow {
                id: row

                required property var modelData

                width: parent.width
                active: modelData.connected
                onClicked: {
                    if (modelData.connected)
                        modelData.disconnect();
                    else if (modelData.paired)
                        modelData.connect();
                    else {
                        modelData.trusted = true;
                        modelData.pair();
                    }
                }

                Text {
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.modelData.connected ? "󰂱" : "󰂯"
                    color: row.modelData.connected ? Theme.accent : Theme.dim
                    font.family: Theme.mono
                    font.pixelSize: 14
                }

                Text {
                    x: 34
                    width: parent.width - 160
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: row.modelData.name || row.modelData.address
                    color: row.modelData.connected ? Theme.bright : Theme.fg
                    font.family: Theme.text
                    font.pixelSize: 13
                    font.weight: Font.DemiBold
                }

                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8

                    Text {
                        visible: row.modelData.batteryAvailable
                        text: Math.round(row.modelData.battery * 100) + "%"
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 11
                    }

                    Badge {
                        text: row.modelData.connected ? "CONNECTED" : row.modelData.pairing ? "PAIRING" : row.modelData.paired ? "PAIRED" : "FOUND"
                        on: row.modelData.connected
                    }
                }
            }
        }
    }
}
