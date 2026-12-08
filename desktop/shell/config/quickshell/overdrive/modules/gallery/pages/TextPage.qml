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
        title: "TXT · ONE TEXT, SEVEN ROLES"
        note: page.usesOf(["Key", "Value", "Note", "Heading"])
        mode: page.mode
        Sample { label: "LABEL"; Txt { role: "label"; text: "CPU" } }
        Sample { label: "VALUE"; Txt { role: "value"; text: "42" } }
        Sample { label: "CAPTION"; Txt { role: "caption"; text: "checked 3 min ago" } }
        Sample { label: "HEADING"; Txt { role: "heading"; text: "OUTPUT" } }
        Sample { label: "TITLE"; Txt { role: "title"; text: "SOUND" } }
        Sample { label: "BODY"; Txt { role: "body"; text: "Warmer colours after sunset" } }
        Sample { label: "DISPLAY"; Txt { role: "display"; text: "16:20" } }
        legacy: [
            Sample { label: "KEY"; Key { text: "CPU" } },
            Sample { label: "VALUE"; Value { text: "42" } },
            Sample { label: "NOTE"; Note { text: "checked 3 min ago" } },
            Sample { label: "HEADING"; Heading { text: "OUTPUT" } }
        ]
    }

    Specimen {
        title: "TORN TEXT"
        note: "THE OD// MARK"
        Sample { label: "TORNTEXT"; TornText { text: "OD//"; font.family: Theme.text; font.pixelSize: Tokens.value; font.bold: true } }
    }
}
