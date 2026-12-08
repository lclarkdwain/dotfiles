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

    Specimen {
        title: "TAG · WHAT A LEADER LINE POINTS AT"
        note: "SQUARE, SEE-THROUGH, A HAIRLINE IN ITS SIGN · LIT WHEN HOVERED OR PICKED"
        mode: page.mode
        Sample { label: "ZONE"; Tag { sign: Theme.warn; Txt { role: "caption"; font.bold: true; color: Theme.warn; text: "TOK" } Txt { role: "caption"; text: "00:52" } Txt { role: "caption"; font.bold: true; color: Theme.warn; text: "+1D" } } }
        Sample { label: "LIT"; Tag { sign: Theme.warn; lit: true; Txt { role: "caption"; font.bold: true; color: Theme.warn; text: "NY" } } }
        Sample { label: "TRACK"; Tag { sign: Theme.sign.audio; Txt { role: "caption"; font.bold: true; color: Theme.sign.audio; text: "♪  SAMPLE TRACK // ARTIST" } } }
    }
}
