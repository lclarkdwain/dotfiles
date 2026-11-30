pragma Singleton
// Backlight level in percent; changes go through brightnessctl
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int percent: 0
    signal changed

    // steps that arrive while brightnessctl runs add up here and run together once it exits
    property int pending: 0

    function step(delta) {
        pending += delta;
        if (!adjust.running)
            flush();
    }

    function flush() {
        if (pending === 0)
            return;
        // backlight only: without one (desktops) brightnessctl falls back to an LED such as Scroll Lock
        adjust.command = ["brightnessctl", "-m", "--class=backlight", "set", pending > 0 ? `${pending}%+` : `${-pending}%-`];
        pending = 0;
        adjust.running = true;
    }

    Process {
        id: adjust
        onExited: root.flush()
        stdout: StdioCollector {
            // machine output: device,class,current,percent%,max
            onStreamFinished: {
                const p = text.trim().split(",");
                if (p.length >= 4) {
                    root.percent = parseInt(p[3]);
                    root.changed();
                }
            }
        }
    }
}
