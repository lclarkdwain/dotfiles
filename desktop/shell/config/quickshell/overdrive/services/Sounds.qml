pragma Singleton
// Event sounds from ../sounds, played only while style.sounds is on; scripts use `qs ipc call sounds play <name>`
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    readonly property string folder: Qt.resolvedUrl("../sounds").toString().replace(/^file:\/\//, "")
    readonly property var names: ["shutter", "rec-start", "rec-stop", "alert", "armed"]

    function play(name) {
        if (!Config.style.sounds || !names.includes(name))
            return;
        Quickshell.execDetached(["pw-play", "--volume", "0.6", folder + "/" + name + ".wav"]);
    }

    IpcHandler {
        target: "sounds"
        function play(name: string): void { root.play(name); }
    }
}
