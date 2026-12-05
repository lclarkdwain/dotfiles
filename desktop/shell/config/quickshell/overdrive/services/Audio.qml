pragma Singleton
// Default output and input volume from PipeWire
import QtQuick
import Quickshell
import Quickshell.Services.Pipewire

Singleton {
    id: root

    readonly property var sink: Pipewire.defaultAudioSink
    readonly property var source: Pipewire.defaultAudioSource
    readonly property bool ready: sink !== null && sink.audio !== null
    readonly property int volume: ready ? Math.round(sink.audio.volume * 100) : 0
    readonly property bool muted: ready && sink.audio.muted
    readonly property bool micMuted: source !== null && source.audio !== null && source.audio.muted
    property var pendingDeviceVolumes: ({})

    function setVolume(percent) {
        if (!ready)
            return;
        const v = Math.max(0, Math.min(100, percent)) / 100;
        // choosing a level means wanting to hear it
        sink.audio.muted = false;
        sink.audio.volume = v;
        setDeviceVolume(sink, v);
    }

    function setSourceVolume(percent) {
        if (!source || !source.audio)
            return;
        const v = Math.max(0, Math.min(100, percent)) / 100;
        source.audio.volume = v;
        setDeviceVolume(source, v);
    }

    function toggleMute() {
        if (ready)
            sink.audio.muted = !sink.audio.muted;
    }

    function toggleMicMute() {
        if (source && source.audio)
            source.audio.muted = !source.audio.muted;
    }

    // Quickshell drops route volume writes when a route has no volumeStep (Bluetooth, for one),
    // so device-backed nodes are also set with wpctl (Quickshell #807); batched every 50ms
    function setDeviceVolume(node, v) {
        // properties stay unset until the node is bound, e.g. a device that just connected
        if (!node || !node.properties || node.properties["card.profile.device"] === undefined)
            return;
        pendingDeviceVolumes[node.id] = v;
        if (!deviceVolumeTimer.running)
            deviceVolumeTimer.start();
    }

    Timer {
        id: deviceVolumeTimer
        interval: 50
        onTriggered: {
            for (const id in root.pendingDeviceVolumes)
                Quickshell.execDetached(["wpctl", "set-volume", id, root.pendingDeviceVolumes[id].toFixed(4)]);
            root.pendingDeviceVolumes = {};
        }
    }

    PwObjectTracker {
        objects: [root.sink, root.source]
    }
}
