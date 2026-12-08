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
        title: "NEON"
        note: "CLICK TO LIGHT · BUZZ STUTTERS"
        Sample {
            label: "LIT / OFF"
            Neon {
                id: neon
                width: Tokens.px(140)
                height: Tokens.px(36)
                color: Theme.accent
                Txt { anchors.centerIn: parent; role: "title"; text: "SIGNAL"; color: Theme.accent }
                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: neon.lit = !neon.lit }
            }
        }
        Sample {
            label: "BUZZ"
            Neon {
                width: Tokens.px(140)
                height: Tokens.px(36)
                buzz: true
                color: Theme.head
                Txt { anchors.centerIn: parent; role: "title"; text: "FAULT" }
            }
        }
    }

    Specimen {
        title: "GLITCH · THE TEAR ON OPEN AND CLOSE"
        note: "CLICK TO TEAR IN / OUT"
        Sample {
            label: "GLITCH"
            Item {
                width: Tokens.px(300)
                height: Tokens.px(130)
                Glitch {
                    id: tear
                    anchors.fill: parent
                    shown: true
                    Panel { anchors.fill: parent; title: "TORN" }
                }
                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: tear.shown = !tear.shown }
            }
        }
    }

    Specimen {
        title: "REDACTED"
        note: "SHOWS WHILE PRIVACY REDACTION IS ON"
        Sample {
            label: "OVER A NAME"
            Txt { role: "value"; text: "home-network-5g"; Redacted { when: true } }
        }
    }
}
