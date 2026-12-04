pragma Singleton
// Active connection summary from NetworkManager
import QtQuick
import Quickshell
import Quickshell.Networking

Singleton {
    id: root

    readonly property var devices: Networking.devices.values
    readonly property var wired: devices.find(d => d.type === DeviceType.Wired && d.connected) ?? null
    readonly property var wifiDevice: devices.find(d => d.type === DeviceType.Wifi) ?? null
    readonly property var wifi: wifiDevice ? (wifiDevice.networks.values.find(n => n.connected) ?? null) : null

    readonly property bool online: wired !== null || wifi !== null
    readonly property string name: wifi ? wifi.name : wired ? "WIRED" : "OFFLINE"
    // 0..100; wired counts as full
    readonly property int strength: wired ? 100 : wifi ? Math.round(wifi.signalStrength > 1 ? wifi.signalStrength : wifi.signalStrength * 100) : 0
}
