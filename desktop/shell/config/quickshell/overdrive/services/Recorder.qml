pragma Singleton
// Screen recording state and the recordings folder; recording itself is overdrive-record
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    property bool recording: false
    // epoch seconds the current recording started; 0 when unknown
    property real started: 0
    readonly property string folder: (Quickshell.env("XDG_VIDEOS_DIR") || Quickshell.env("HOME") + "/Videos") + "/Recordings"
    readonly property string file: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/record/recording.mp4"

    function run(args) {
        Quickshell.execDetached([Quickshell.env("HOME") + "/.local/bin/overdrive-record", ...args]);
        check.restart();
    }

    // elapsed time as M:SS or H:MM:SS
    function elapsed(now) {
        const s = started > 0 ? Math.max(0, Math.floor(now / 1000 - started)) : 0;
        const h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60), sec = String(s % 60).padStart(2, "0");
        return h > 0 ? h + ":" + String(m).padStart(2, "0") + ":" + sec : m + ":" + sec;
    }

    onRecordingChanged: {
        started = 0;
        if (recording)
            birth.running = true;
        Sounds.play(recording ? "rec-start" : "rec-stop");
    }

    Process {
        id: pidof
        command: ["pidof", "gpu-screen-recorder"]
        onExited: code => root.recording = code === 0
    }

    // start time from the output file, so a shell restart keeps the count
    Process {
        id: birth
        command: ["stat", "-c", "%W %Y", root.file]
        stdout: StdioCollector {
            onStreamFinished: {
                const [born, modified] = text.trim().split(" ").map(Number);
                root.started = born > 0 ? born : modified > 0 ? modified : Date.now() / 1000;
            }
        }
        onExited: code => {
            if (code !== 0)
                root.started = Date.now() / 1000;
        }
    }

    // poll fast while recording or the sidebar is open, slowly otherwise to catch a crashed recorder
    Timer {
        interval: root.viewers > 0 || root.recording ? 2000 : 15000
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: pidof.running = true
    }

    Timer {
        id: check
        interval: 1200
        onTriggered: pidof.running = true
    }

    // overdrive-record calls this after starting or stopping
    IpcHandler {
        target: "recorder"
        function refresh(): void { pidof.running = true; }
    }
}
