// Password buffer and PAM check (hyprlock's policy), shared by every lock surface
import QtQuick
import Quickshell
import Quickshell.Services.Pam

Scope {
    id: root

    property string buffer: ""
    // idle, busy (PAM is checking), denied, granted
    property string state: "idle"
    property int fails: 0
    // counts every keystroke, so animations can alternate
    property int hits: 0
    property string message: ""

    readonly property bool busy: state === "busy"
    readonly property bool denied: state === "denied"
    readonly property bool granted: state === "granted"
    // the scheme's ANSI green; the shell palette has none
    readonly property color success: "#3dffa0"

    signal keyed
    signal failed
    // the check passed and the opening animation has played
    signal unlocked

    function type(text) {
        if (busy || granted)
            return;
        if (denied)
            state = "idle";
        buffer += text;
        hits++;
        keyed();
    }

    function erase() {
        if (busy || granted || buffer === "")
            return;
        buffer = buffer.slice(0, -1);
        hits++;
        keyed();
    }

    function clear() {
        if (!busy && !granted)
            buffer = "";
    }

    function submit() {
        if (busy || granted || buffer === "")
            return;
        state = "busy";
        message = "";
        pam.start();
        timeout.restart();
    }

    function reset() {
        pam.abort();
        buffer = "";
        state = "idle";
        message = "";
        hits = 0;
    }

    PamContext {
        id: pam

        config: "hyprlock"

        onPamMessage: {
            if (responseRequired)
                respond(root.buffer);
            else if (message)
                root.message = message;
        }

        onCompleted: result => {
            timeout.stop();
            if (result === PamResult.Success) {
                root.state = "granted";
                opening.restart();
            } else {
                root.state = "denied";
                root.fails++;
                root.buffer = "";
                root.failed();
            }
        }

        // PAM itself failed
        onError: error => {
            timeout.stop();
            root.state = "denied";
            root.buffer = "";
            root.message = "PAM ERROR";
            root.failed();
        }
    }

    // give up on a check that never answers
    Timer {
        id: timeout
        interval: 10000
        onTriggered: {
            pam.abort();
            root.state = "denied";
            root.buffer = "";
            root.message = "TIMED OUT";
            root.failed();
        }
    }

    Timer {
        id: opening
        interval: 1500
        onTriggered: root.unlocked()
    }
}
