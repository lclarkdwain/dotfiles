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
    // what a success unlocks: "lock" or "preview", set by reset()
    property string realm: ""
    property string grantedRealm: ""

    readonly property bool busy: state === "busy"
    readonly property bool denied: state === "denied"
    readonly property bool granted: state === "granted"
    // the scheme's ANSI green; the shell palette has none
    readonly property color success: "#3dffa0"

    signal keyed
    signal failed
    // the check passed and the opening animation has played; realm is what it was granted for
    signal unlocked(string realm)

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

    function deny(why) {
        state = "denied";
        buffer = "";
        message = why;
        fails++;
        failed();
    }

    function submit() {
        if (busy || granted || buffer === "")
            return;
        state = "busy";
        message = "";
        if (!pam.start()) {
            deny("PAM START FAILED");
            return;
        }
        timeout.restart();
    }

    // stops every check and timer, so nothing from before can unlock what comes after
    function reset(newRealm) {
        opening.stop();
        timeout.stop();
        pam.abort();
        buffer = "";
        state = "idle";
        message = "";
        hits = 0;
        fails = 0;
        realm = newRealm;
        grantedRealm = "";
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

        // also runs after onError, with PamResult.Error
        onCompleted: result => {
            timeout.stop();
            if (result === PamResult.Success) {
                root.state = "granted";
                root.grantedRealm = root.realm;
                opening.interval = root.openingMs;
                opening.restart();
            } else {
                root.deny(result === PamResult.Error ? "PAM ERROR" : "");
            }
        }
    }

    // give up on a check that never answers
    Timer {
        id: timeout
        interval: 10000
        onTriggered: {
            pam.abort();
            root.deny("TIMED OUT");
        }
    }

    // how long the unlock animation plays before the session is handed back, and how long a skipped one takes
    readonly property int openingMs: 2600
    readonly property int skipMs: 300

    // every screen jumps to its ending when the animation is skipped
    signal hurried

    // the animation is cut short: hand back once the skipped ending has played
    function hurry() {
        if (granted && opening.running && opening.interval > skipMs) {
            opening.interval = skipMs; // a running Timer restarts on a new interval
            hurried();
        }
    }

    Timer {
        id: opening
        interval: root.openingMs
        onTriggered: root.unlocked(root.grantedRealm)
    }
}
