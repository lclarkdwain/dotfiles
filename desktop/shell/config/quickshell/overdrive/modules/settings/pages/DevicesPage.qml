// Bluetooth: adapter switches and every known or nearby device
import QtQuick
import Quickshell
import Quickshell.Bluetooth
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var adapter: Bt.adapter
    readonly property var devices: adapter ? adapter.devices.values.slice().sort((a, b) => (b.connected - a.connected) || (b.paired - a.paired) || (a.name || "").localeCompare(b.name || "")) : []

    Component.onDestruction: if (adapter && adapter.discovering) adapter.discovering = false

    SettingsSection {
        title: "ADAPTER"

        Note {
            visible: !root.adapter
            text: "NO BLUETOOTH ADAPTER FOUND"
        }

        SettingRow {
            visible: root.adapter !== null
            label: "BLUETOOTH"
            description: root.adapter ? root.adapter.name : ""
            Toggle { on: Bt.enabled; onToggled: root.adapter.enabled = !root.adapter.enabled }
        }

        SettingRow {
            visible: root.adapter !== null
            label: "SCAN FOR DEVICES"
            description: "Look for nearby devices to pair. Stops when you leave this page."
            Toggle { on: root.adapter !== null && root.adapter.discovering; onToggled: root.adapter.discovering = !root.adapter.discovering }
        }

        SettingRow {
            visible: root.adapter !== null
            label: "VISIBLE TO OTHERS"
            description: "Let other devices find this computer."
            Toggle { on: root.adapter !== null && root.adapter.discoverable; onToggled: root.adapter.discoverable = !root.adapter.discoverable }
        }
    }

    SettingsSection {
        title: "DEVICES : " + root.devices.length

        Repeater {
            model: root.devices

            ListRow {
                id: row

                required property var modelData

                width: parent.width
                height: 40
                active: modelData.connected

                Text {
                    x: 12
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.modelData.connected ? "󰂱" : "󰂯"
                    color: row.modelData.connected ? Theme.accent : Theme.dim
                    font.family: Theme.icon
                    font.pixelSize: 16
                }

                Column {
                    x: 40
                    width: parent.width - 360
                    anchors.verticalCenter: parent.verticalCenter

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        text: row.modelData.name || row.modelData.address
                        color: row.modelData.connected ? Theme.bright : Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 13
                        font.weight: Font.DemiBold

                        Redacted {}
                    }

                    Note {
                        text: Redact.mask(row.modelData.address) + (row.modelData.batteryAvailable ? "   BATTERY " + Math.round(row.modelData.battery * 100) + "%" : "")
                    }
                }

                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 8
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6

                    Badge {
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.connected ? "CONNECTED" : row.modelData.pairing ? "PAIRING" : row.modelData.paired ? "PAIRED" : "NEW"
                        on: row.modelData.connected
                    }

                    Button {
                        text: row.modelData.connected ? "DISCONNECT" : row.modelData.paired ? "CONNECT" : "PAIR"
                        busy: row.modelData.pairing || row.modelData.state === BluetoothDeviceState.Connecting || row.modelData.state === BluetoothDeviceState.Disconnecting
                        onClicked: Bt.activate(row.modelData)
                    }

                    Button {
                confirm: true
                        visible: row.modelData.paired
                        text: "FORGET"
                        danger: true
                        onClicked: row.modelData.forget()
                    }
                }
            }
        }
    }
}
