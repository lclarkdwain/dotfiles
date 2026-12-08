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
        title: "PANEL · WORK PANELS, NO HOLO"
        note: page.usesOf(["Frame"])
        mode: page.mode

        Sample {
            label: "TITLE, SUBTITLE, HEADER ITEMS"
            Panel {
                width: Tokens.px(420)
                height: Tokens.px(200)
                title: "NETWORK"
                subtitle: "WI-FI"
                sign: Theme.sign.network
                headerRight: Chip { text: "ONLINE"; tone: "on"; sign: Theme.sign.network }
                Column {
                    width: parent.width
                    Entry { glyph: "󰖩"; label: "[NETWORK]"; description: "Connected · 5 GHz"; selected: true; sign: Theme.sign.network; secret: true }
                    Entry { glyph: "󰖩"; label: "[OTHER NETWORK]"; description: "Saved"; clickable: true; leads: true }
                }
            }
        }

        legacy: [
            Sample { label: "FRAME"; Frame { width: Tokens.px(420); height: Tokens.px(200); title: "NETWORK"; subtitle: "WI-FI" } }
        ]
    }

    Specimen {
        title: "PANEL · READOUT, WITH HOLO"
        note: "NEW"

        Sample {
            label: "HOLO: ECHO OUTLINE, CROSSING GUIDES, TICKS"
            Item {
                width: Tokens.px(460)
                height: Tokens.px(240)
                Panel {
                    x: Tokens.px(24)
                    y: Tokens.px(24)
                    width: Tokens.px(400)
                    height: Tokens.px(190)
                    title: "SYSTEM"
                    holo: true
                    Row {
                        spacing: Tokens.s6
                        Txt { role: "display"; text: "12" }
                        Column {
                            spacing: Tokens.s3
                            anchors.verticalCenter: parent.verticalCenter
                            Txt { role: "label"; text: "CPU %" }
                            Meter { count: 20; value: 12; color: Theme.sign.system }
                        }
                    }
                }
            }
        }
    }

    Specimen {
        title: "CARD"
        note: page.usesOf(["Card"])
        Sample {
            label: "INSIDE A PANEL"
            Card { width: Tokens.px(300); height: Tokens.px(110); title: "OUTPUT"; note: "2 DEVICES"; edge: Theme.sign.audio }
        }
    }
}
