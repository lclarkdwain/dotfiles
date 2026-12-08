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
        title: "CHAMFER · THE BASE SHAPE"
        note: page.usesOf(["Chamfer"])
        Sample { label: "SMALL CUT"; Chamfer { width: Tokens.px(120); height: Tokens.px(40); topRight: Tokens.cutSmall } }
        Sample { label: "MID CUT"; Chamfer { width: Tokens.px(120); height: Tokens.px(60); topRight: Tokens.cutMid; stroke: Theme.accent } }
        Sample { label: "TWO CUTS"; Chamfer { width: Tokens.px(120); height: Tokens.px(60); topRight: Tokens.cutMid; bottomLeft: Tokens.cutMid; stroke: Theme.head } }
    }

    Specimen {
        title: "HUDFRAME · PANELS AND CARDS"
        note: page.usesOf(["HudFrame", "Hatch", "Rule"])
        mode: page.mode
        Sample { label: "PANEL"; HudFrame { width: Tokens.px(280); height: Tokens.px(150) } }
        Sample { label: "CARD (SUB)"; HudFrame { width: Tokens.px(240); height: Tokens.px(110); sub: true; sign: Theme.sign.audio } }
        legacy: [
            Sample { label: "HATCH"; Hatch { width: Tokens.px(120); height: Tokens.px(30) } },
            Sample { label: "RULE"; Rule { width: Tokens.px(200); height: Tokens.px(10) } }
        ]
    }

    Specimen {
        title: "HOLO · READOUT PANELS ONLY"
        note: "NEW · CLICK TO REPLAY THE DRAW-ON"

        Sample {
            label: "HOLO OVER A HUDFRAME"
            Item {
                width: Tokens.px(380)
                height: Tokens.px(200)

                Item {
                    x: Tokens.px(30)
                    y: Tokens.px(30)
                    width: Tokens.px(320)
                    height: Tokens.px(140)

                    Holo { id: holo; anchors.fill: parent }
                    HudFrame { anchors.fill: parent; fill: Qt.alpha(Theme.bg, Tokens.panelAlpha) }
                    Txt { anchors.centerIn: parent; role: "display"; text: "12%" }
                }

                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: { holo.shown = false; replay.restart(); }
                }

                Timer { id: replay; interval: 250; onTriggered: holo.shown = true }
            }
        }
    }
}
