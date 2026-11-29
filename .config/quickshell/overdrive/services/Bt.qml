pragma Singleton
// Bluetooth adapter power and connected device count
import QtQuick
import Quickshell
import Quickshell.Bluetooth

Singleton {
    readonly property var adapter: Bluetooth.defaultAdapter
    readonly property bool enabled: adapter !== null && adapter.enabled
    readonly property int connected: adapter ? adapter.devices.values.filter(d => d.connected).length : 0
}
