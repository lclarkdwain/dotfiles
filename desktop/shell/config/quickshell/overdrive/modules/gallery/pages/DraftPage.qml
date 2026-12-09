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
        title: "DRAFT · THE OPENING, FROZEN"
        note: "DRAG THE BOX OUT · LINES PAST THE CORNERS · GLITCH IN"
        Repeater {
            model: [{ d: 0.3, p: 0, t: 1, l: "DRAG" }, { d: 0.75, p: 0, t: 1, l: "DRAG" }, { d: 1, p: 0.5, t: 1, l: "LINES" }, { d: 1, p: 1, t: 0.67, l: "GLITCH" }, { d: 1, p: 1, t: 0.34, l: "GLITCH" }, { d: 1, p: 1, t: 0, l: "OPEN" }]
            Sample {
                id: stage
                required property var modelData
                label: modelData.l
                Item {
                    width: Tokens.px(190)
                    height: Tokens.px(96)
                    Draft {
                        width: parent.width
                        height: parent.height
                        title: "SIGNAL"
                        tag: "12:04"
                        d: stage.modelData.d
                        p: stage.modelData.p
                        torn: stage.modelData.t
                        Txt { role: "body"; text: "Build finished"; color: Theme.bright; font.bold: true }
                    }
                }
            }
        }
    }

    // the OSD: label, meter and value in balanced columns; upright segments
    component OsdBody: Draft {
        id: od
        property string kind: "VOLUME"
        property real level: 45
        property bool muted: false
        readonly property real labelWidth: Tokens.px(104)
        readonly property real valueWidth: Tokens.px(64)
        width: Tokens.px(400)
        height: Tokens.px(60)
        sign: kind === "VOLUME" ? Theme.sign.audio : Theme.sign.power
        Txt {
            anchors.verticalCenter: parent.verticalCenter
            width: od.labelWidth
            role: "label"
            text: od.kind
            color: Theme.fg
        }
        Meter {
            x: od.labelWidth
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - od.labelWidth - od.valueWidth - Tokens.s4
            height: Tokens.px(12)
            stretch: true
            count: 20
            spacing: 3
            value: od.level
            color: od.muted ? Qt.alpha(od.sign, 0.3) : od.sign
            off: Qt.alpha(od.sign, 0.14)
        }
        Txt {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: od.valueWidth
            horizontalAlignment: Text.AlignRight
            role: "value"
            font.pixelSize: Tokens.px(od.muted ? 13 : 22)
            text: od.muted ? "MUTED" : Math.round(od.level)
            color: od.muted ? Theme.glitch : Theme.bright
        }
    }

    // OSD v2: the meter takes the width, label and value under it. A change sets off an electric burst
    // over the meter, strongest on the segments it added or removed
    component LevelOsd: Draft {
        id: lo
        property string kind: "VOLUME"
        property real level: 45
        property bool muted: false
        property bool horizontal: false
        // for stills: a burst held at this point (0..1) over segments from..lit
        property real frozenAt: -1
        property int from: lit
        readonly property int count: 24
        readonly property int lit: Math.round(Math.max(0, Math.min(100, level)) / 100 * count)
        readonly property real gap: 3
        readonly property real inner: width - margin - Tokens.s3 - pad
        readonly property real seg: (inner - (count - 1) * gap) / count
        readonly property real barH: Tokens.px(16)
        // room above and below the meter for the slivers to jump into
        readonly property real room: Tokens.px(14)

        width: Tokens.px(420)
        height: Tokens.px(74)
        sign: kind === "VOLUME" ? Theme.sign.audio : Theme.sign.power

        onLitChanged: {
            if (frozenAt < 0)
                zap.zap(Math.min(from, lit) / count, Math.max(from, lit) / count);
            from = lit;
        }

        Item {
            width: lo.inner
            height: lo.height - 2 * lo.pad

            Zap {
                id: zap
                y: Tokens.px(4) - lo.room
                width: parent.width
                height: lo.barH + 2 * lo.room
                frozen: lo.frozenAt >= 0
                horizontal: lo.horizontal
                progress: lo.frozenAt >= 0 ? lo.frozenAt : 0
                from: lo.frozenAt >= 0 ? Math.min(lo.from, lo.lit) / lo.count : 0
                to: lo.frozenAt >= 0 ? Math.max(lo.from, lo.lit) / lo.count : 1

                Repeater {
                    model: lo.count
                    Rectangle {
                        required property int index
                        x: index * (lo.seg + lo.gap)
                        y: lo.room
                        width: lo.seg
                        height: lo.barH
                        color: lo.muted ? Qt.alpha(lo.sign, 0.25) : index < lo.lit ? lo.sign : Qt.alpha(lo.sign, 0.13)
                    }
                }
            }

            Txt {
                anchors.bottom: parent.bottom
                role: "caption"
                text: lo.kind
                color: Qt.alpha(lo.sign, 0.75)
            }
            Txt {
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                anchors.bottomMargin: -Tokens.px(3)
                role: "value"
                font.pixelSize: Tokens.px(lo.muted ? 12 : 18)
                text: lo.muted ? "MUTED" : Math.round(lo.level)
                color: lo.muted ? Theme.glitch : Theme.bright
            }
        }
    }

    Specimen {
        title: "OSD · ELECTRIC BURST ON CHANGE"
        note: "ONLY THE SEGMENTS ADDED OR REMOVED TEAR · LIVE DEMOS CHANGE EVERY 1.4S · STILLS 30 → 45"
        Sample {
            label: "LIVE · VERTICAL"
            LevelOsd {
                id: demo
                Timer {
                    interval: 1400; running: true; repeat: true
                    property int i: 0
                    onTriggered: { i = (i + 1) % 6; demo.level = [45, 62, 38, 80, 20, 55][i]; }
                }
            }
        }
        Sample {
            label: "LIVE · HORIZONTAL (LIKE OD//)"
            LevelOsd {
                id: demoH
                horizontal: true
                Timer {
                    interval: 1400; running: true; repeat: true
                    property int i: 0
                    onTriggered: { i = (i + 1) % 6; demoH.level = [45, 62, 38, 80, 20, 55][i]; }
                }
            }
        }
        Sample { label: "STILL · VERTICAL"; LevelOsd { level: 45; from: 7; frozenAt: 0.15 } }
        Sample { label: "STILL · HORIZONTAL"; LevelOsd { level: 45; from: 7; frozenAt: 0.15; horizontal: true } }
        Sample { label: "BRIGHTNESS"; LevelOsd { kind: "BRIGHTNESS"; level: 80 } }
        Sample { label: "MUTED"; LevelOsd { level: 45; muted: true } }
    }

    Specimen {
        title: "POWER MENU · CELLS OF THE FRAME"
        note: "DIVIDERS ARE DRAFTING LINES LIKE THE MARGIN LINE · SELECTED CELL CROSSED · REBOOT ARMED"
        Rectangle {
            width: Tokens.px(1100)
            height: Tokens.px(360)
            color: Qt.alpha(Theme.crust, 0.9)
            Draft {
                id: power
                anchors.centerIn: parent
                width: Tokens.px(720)
                height: Tokens.px(170)
                title: "SESSION"
                tag: "PWR-01"
                sign: Theme.head
                cells: 5
                selected: 3
                Row {
                    Repeater {
                        model: [{ k: "L", l: "LOCK", g: "\u{f033e}" }, { k: "O", l: "LOG OUT", g: "󰍃" }, { k: "S", l: "SUSPEND", g: "󰒲" }, { k: "R", l: "REBOOT", g: "\u{f0709}", d: true }, { k: "P", l: "SHUT DOWN", g: "⏻", d: true }]
                        Item {
                            required property var modelData
                            required property int index
                            readonly property bool armed: index === 3
                            width: power.cellWidth
                            height: power.height - power.head - 2
                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: parent.height * 0.24
                                text: parent.modelData.g
                                color: parent.armed || parent.modelData.d ? Theme.glitch : Theme.fg
                                font.family: Theme.icon
                                font.pixelSize: Tokens.px(28)
                            }
                            Txt {
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: parent.height * 0.66
                                role: "label"
                                text: parent.armed ? "PRESS AGAIN" : parent.modelData.l
                                color: parent.armed ? Theme.glitch : Theme.fg
                            }
                            Txt {
                                x: Tokens.s3
                                y: Tokens.s2
                                role: "caption"
                                text: parent.modelData.k
                                color: Qt.alpha(Theme.head, 0.6)
                            }
                        }
                    }
                }
            }
        }
    }

    Specimen {
        title: "DRAFT · TOAST"
        note: "NEW · CLICK THE FRAME TO REPLAY"
        Sample {
            label: "TOAST"
            Draft {
                id: toast
                width: Tokens.px(380)
                height: Tokens.px(104)
                title: "SIGNAL"
                tag: "12:04"
                sign: Theme.sign.network
                Column {
                    width: parent.width
                    spacing: Tokens.s2
                    Txt { role: "body"; text: "Build finished"; color: Theme.bright; font.bold: true }
                    Txt { role: "body"; width: parent.width; wrapMode: Text.Wrap; text: "overdrive 0.0.0-dev built 33 packages in 24s"; color: Theme.muted }
                }
                MouseArea { anchors.fill: parent; onClicked: toast.replay() }
            }
        }
    }
}
