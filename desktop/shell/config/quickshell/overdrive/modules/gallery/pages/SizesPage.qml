import QtQuick
import qs.components
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s5

    Specimen {
        title: "TEXT SIZES · TOKENS"
        note: "ONE SCALE FOR EVERY PANEL"
        Repeater {
            model: [["TINY", Tokens.tiny], ["CAPTION", Tokens.caption], ["SMALL", Tokens.small], ["BODY", Tokens.body], ["ROW", Tokens.row], ["LEAD", Tokens.lead], ["TITLE", Tokens.title], ["VALUE", Tokens.value], ["DISPLAY", Tokens.display]]
            Sample {
                required property var modelData
                label: modelData[0] + " · " + modelData[1]
                Txt { text: "Aa 42"; font.pixelSize: modelData[1]; color: Theme.fg }
            }
        }
    }

    Specimen {
        title: "SPACING STEPS"
        note: "S1 … S7"
        Repeater {
            model: [["S1", Tokens.s1], ["S2", Tokens.s2], ["S3", Tokens.s3], ["S4", Tokens.s4], ["S5", Tokens.s5], ["S6", Tokens.s6], ["S7", Tokens.s7]]
            Sample {
                required property var modelData
                label: modelData[0] + " · " + modelData[1]
                Rectangle { width: modelData[1]; height: Tokens.px(24); color: Theme.accent }
            }
        }
    }

    Specimen {
        title: "MOTION"
        note: "CLICK A BAR TO REPLAY"
        Repeater {
            model: [["FLICK", Tokens.flick], ["SNAP", Tokens.snap], ["MOVE", Tokens.move], ["REVEAL", Tokens.reveal], ["PULSE", Tokens.pulse]]
            Sample {
                id: sample
                required property var modelData
                label: modelData[0] + " · " + modelData[1] + "MS"
                Rectangle {
                    width: Tokens.px(160)
                    height: Tokens.px(8)
                    color: Theme.line
                    Rectangle {
                        id: fill
                        height: parent.height
                        color: Theme.accent
                        NumberAnimation on width { id: run; from: 0; to: Tokens.px(160); duration: sample.modelData[1]; easing.type: Easing.OutCubic }
                    }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: run.restart() }
                }
            }
        }
    }

    Specimen {
        title: "COLOURS · FROM THE ACTIVE SCHEME"
        note: "SIGN COLOURS: ONE PER AREA"
        Repeater {
            model: [["ACCENT", Theme.accent], ["HEAD", Theme.head], ["FG", Theme.fg], ["MUTED", Theme.muted], ["LINE", Theme.line], ["WARN", Theme.warn], ["ALERT", Theme.alert], ["SYSTEM", Theme.sign.system], ["MEMORY", Theme.sign.memory], ["AUDIO", Theme.sign.audio], ["POWER", Theme.sign.power], ["NETWORK", Theme.sign.network]]
            Sample {
                required property var modelData
                label: modelData[0]
                Rectangle { width: Tokens.px(56); height: Tokens.px(28); color: modelData[1]; border.color: Theme.line }
            }
        }
    }
}
