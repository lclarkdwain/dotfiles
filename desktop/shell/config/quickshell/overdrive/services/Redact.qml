pragma Singleton
// Whether sensitive text is covered: always (Toggles.redact), or while the screen is shared, recorded or captured
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // a screenshot is being taken; overdrive-screenshot sets and clears it around the capture
    property bool capturing: false
    readonly property bool active: Toggles.redact || Config.privacy.autoRedact && (capturing || Privacy.screen || Recorder.recording)

    // the value, or [REDACTED] while redacting; for values inside a sentence
    function mask(text: string): string {
        return active && text !== "" ? "[REDACTED]" : text;
    }

    // clears a capture whose script died before releasing it
    Timer {
        id: expiry
        interval: 3000
        onTriggered: root.capturing = false
    }

    IpcHandler {
        target: "redact"
        // returns whether text is now covered
        function capture(): bool {
            root.capturing = true;
            expiry.restart();
            return root.active;
        }
        function release(): void { root.capturing = false; }
        function toggle(): void { Toggles.redact = !Toggles.redact; }
    }
}
