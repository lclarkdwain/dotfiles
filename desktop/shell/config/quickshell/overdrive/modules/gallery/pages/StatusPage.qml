import QtQuick
import qs.components
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})
    function usesOf(names: var): string {
        const n = names.reduce((sum, k) => sum + (page.uses[k] || 0), 0);
        return n + " OLD USES LEFT · " + names.join(", ").toUpperCase();
    }

    spacing: Tokens.s5

    Specimen {
        title: "CHIP · ONE TAG, FOUR TONES"
        note: page.usesOf(["Badge", "AlertChip", "BarAlert"])
        mode: page.mode
        Sample { label: "NEUTRAL"; Chip { text: "2 DEVICES" } }
        Sample { label: "ON"; Chip { text: "CONNECTED"; tone: "on"; sign: Theme.sign.network } }
        Sample { label: "WARN"; Chip { text: "CPU 92"; icon: "󰍛"; tone: "warn" } }
        Sample { label: "ALERT · FILLED"; Chip { text: "BAT 8%"; icon: "󰂃"; tone: "alert"; filled: true } }
        Sample { label: "ALERT · PULSE"; Chip { text: "REC 02:14"; icon: "󰑊"; tone: "alert"; filled: true; pulse: true } }
        legacy: [
            Sample { label: "BADGE"; Badge { text: "ON"; on: true } },
            Sample { label: "ALERTCHIP"; AlertChip { text: "BAT 8%"; icon: "󰂃" } }
        ]
    }
}
