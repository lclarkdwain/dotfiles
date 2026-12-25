// Bluetooth controls for the BT card and Controls: the radio and scan switches, then known and nearby
// devices, connected first; a click connects or disconnects. Scanning stops when hidden. Device names are
// redacted while privacy redaction is on.
import QtQuick
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    readonly property var adapter: Bt.adapter
    readonly property int most: 9
    readonly property var devices: found.slice(0, most)
    readonly property var found: adapter ? adapter.devices.values.slice().sort((a, b) => (b.connected - a.connected) || (b.paired - a.paired) || (a.name || "").localeCompare(b.name || "")) : []

    spacing: Tokens.s3

    function stopScan() {
        if (adapter && adapter.discovering)
            adapter.discovering = false;
    }
    Component.onDestruction: stopScan()
    onVisibleChanged: if (!visible) stopScan()

    Item {
        width: parent.width
        height: switches.implicitHeight

        Txt {
            role: "caption"
            anchors.verticalCenter: parent.verticalCenter
            text: !root.adapter ? "NO ADAPTER" : !root.adapter.enabled ? "BLUETOOTH OFF" : root.adapter.discovering ? "SCANNING…" : root.found.length + (root.found.length === 1 ? " DEVICE KNOWN" : " DEVICES KNOWN")
        }
        Row {
            id: switches
            anchors.right: parent.right
            spacing: Tokens.s5
            Switch {
                label: "SCAN"
                on: root.adapter !== null && root.adapter.discovering
                sign: Theme.sign.network
                onToggled: if (root.adapter) root.adapter.discovering = !root.adapter.discovering
            }
            Switch {
                label: "BT"
                on: Bt.enabled
                sign: Theme.sign.network
                onToggled: if (root.adapter) root.adapter.enabled = !root.adapter.enabled
            }
        }
    }

    Section {
        width: parent.width
        light: true
        title: "DEVICES"
        collapsible: false
        sign: Theme.sign.network

        Repeater {
            model: root.devices
            Entry {
                id: row
                required property var modelData
                width: parent.width
                glyph: modelData.connected ? "󰂱" : "󰂯"
                label: modelData.name || modelData.address
                secret: true
                description: modelData.batteryAvailable ? "BATTERY  " + Math.round(modelData.battery * 100) + "%" : ""
                clickable: true
                selected: modelData.connected
                sign: Theme.sign.network
                onClicked: Bt.activate(modelData)

                Chip {
                    text: row.modelData.connected ? "CONNECTED" : row.modelData.pairing ? "PAIRING" : row.modelData.paired ? "PAIRED" : "FOUND"
                    tone: row.modelData.connected ? "on" : "neutral"
                    pulse: row.modelData.pairing
                    sign: Theme.sign.network
                }
            }
        }
    }

    Entry {
        visible: root.found.length > root.most
        width: parent.width
        label: (root.found.length - root.most) + " MORE"
        description: "The full list is in Settings"
        leads: true
        clickable: true
        sign: Theme.sign.network
        onClicked: Panels.openSettings(SettingsPages.pages.findIndex(p => p.file === "DevicesPage"))
    }
}
