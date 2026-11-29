pragma Singleton
// Backlight level in percent; changes go through brightnessctl
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int percent: 0
    signal changed

    function step(delta) {
        adjust.command = ["brightnessctl", "-m", "set", delta > 0 ? `${delta}%+` : `${-delta}%-`];
        adjust.running = true;
    }

    Process {
        id: adjust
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
