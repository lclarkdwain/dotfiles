pragma Singleton
// Bluetooth adapter power, connected device count, and pairing without an agent
import QtQuick
import Quickshell
import Quickshell.Bluetooth

Singleton {
    id: root

    readonly property var adapter: Bluetooth.defaultAdapter
    readonly property bool enabled: adapter !== null && adapter.enabled
    readonly property int connected: adapter ? adapter.devices.values.filter(d => d.connected).length : 0
    // device being paired by activate(), connected once its pairing completes
    property var pending: null
    // no agent runs, so the adapter is only bondable while this holds it pairable
    readonly property bool wantPairable: adapter !== null && adapter.enabled && (adapter.discovering || pending !== null)

    // Disconnects, connects, or pairs then connects, depending on the device's state
    function activate(d) {
        if (d.connected) {
            d.disconnect();
        } else if (d.paired) {
            d.connect();
        } else {
            pending = d;
            d.trusted = true;
            d.pair();
        }
    }

    onWantPairableChanged: if (adapter && adapter.enabled) adapter.pairable = wantPairable
    onEnabledChanged: if (!enabled) pending = null

    Connections {
        target: root.pending
        ignoreUnknownSignals: true

        function onPairedChanged() {
            if (!target.paired)
                return;
            target.connect();
            root.pending = null;
        }
        function onPairingChanged() {
            if (!target.pairing && !target.paired)
                root.pending = null;
        }
    }
}
