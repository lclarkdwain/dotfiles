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

    property var history: []

    Timer {
        interval: 600
        repeat: true
        running: page.visible
        triggeredOnStart: true
        onTriggered: {
            const v = page.history.concat([20 + Math.round(Math.random() * 50)]);
            page.history = v.length > 60 ? v.slice(v.length - 60) : v;
        }
    }

    Specimen {
        title: "METER · STRAIGHT SEGMENTS"
        note: page.usesOf(["Seg", "Gauge"])
        mode: page.mode
        Sample { label: "LEVEL"; Meter { value: 65; color: Theme.sign.audio } }
        Sample { label: "HOT"; Meter { value: 92; hot: true; color: Theme.sign.system } }
        Sample { label: "STRETCHED"; Meter { width: Tokens.px(220); stretch: true; count: 20; value: 40; color: Theme.sign.power } }
        Sample { label: "VERTICAL"; Meter { height: Tokens.px(90); vertical: true; count: 12; value: 70; color: Theme.sign.memory; thickness: 5 } }
        Sample { label: "BUSY"; Meter { width: Tokens.px(220); stretch: true; count: 20; busy: true; color: Theme.accent } }
        legacy: [
            Sample { label: "SEG"; Seg { value: 65 } },
            Sample { label: "GAUGE"; Gauge { label: "CPU"; value: 42 } }
        ]
    }

    Specimen {
        title: "GRAPH · SPARKLINE"
        note: page.usesOf(["Graph"])
        Sample { label: "LIVE"; Graph { width: Tokens.px(320); height: Tokens.px(60); values: page.history } }
    }

    Specimen {
        title: "RING · READOUT PANELS ONLY"
        note: "NEW"
        Sample {
            label: "LIVE VALUE"
            Ring {
                width: Tokens.px(200)
                height: Tokens.px(200)
                value: page.history.length ? page.history[page.history.length - 1] : 0
                Column {
                    Txt { role: "display"; text: page.history.length ? page.history[page.history.length - 1] : "0"; anchors.horizontalCenter: parent.horizontalCenter }
                    Txt { role: "label"; text: "CPU %"; anchors.horizontalCenter: parent.horizontalCenter }
                }
            }
        }
        Sample {
            label: "HOT"
            Ring {
                width: Tokens.px(160)
                height: Tokens.px(160)
                value: 91
                hot: true
                color: Theme.sign.memory
                Txt { role: "value"; text: "91"; color: Theme.warn }
            }
        }
    }
}
