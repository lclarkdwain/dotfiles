// The system monitor's contents: CPU | GPU and memory | thermals, power, storage, network | processes
import QtQuick
import qs.components
import qs.services
import qs.theme
import "../hud"

Row {
    id: root

    readonly property var m: Monitor
    readonly property int gap: Tokens.s6
    // the tallest of the first three columns; processes take the same height
    readonly property real colHeight: Math.max(cpuCol.implicitHeight, midCol.implicitHeight, sideCol.implicitHeight)

    spacing: gap
    Component.onCompleted: Monitor.viewers += 1
    Component.onDestruction: Monitor.viewers -= 1

    function hot(v, crit) {
        return crit > 0 && v >= crit * 0.85;
    }
    function ghz(mhz) {
        return (mhz / 1000).toFixed(1);
    }

    // a label on the left, its value on the right
    component Line: Item {
        property string k
        property string v
        property color tint: Theme.fg
        width: parent.width
        height: Tokens.px(18)
        Txt { anchors.verticalCenter: parent.verticalCenter; role: "label"; text: parent.k }
        Txt { anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: parent.tint; text: parent.v }
    }
    // a label, a segment bar and its value
    component BarLine: Item {
        property string k
        property string v
        property real value
        property bool warm: false
        property color tint: Theme.accent
        property real labelWidth: Tokens.px(118)
        width: parent.width
        height: Tokens.px(18)
        Txt { width: parent.labelWidth; elide: Text.ElideRight; anchors.verticalCenter: parent.verticalCenter; role: "label"; text: parent.k }
        Seg {
            x: parent.labelWidth
            width: parent.width - parent.labelWidth - Tokens.px(84)
            height: Tokens.px(8)
            anchors.verticalCenter: parent.verticalCenter
            stretch: true
            count: 24
            value: parent.value
            on: parent.tint
            hot: parent.warm
            hotColor: Theme.glitch
        }
        Txt { anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: parent.warm ? Theme.glitch : Theme.bright; text: parent.v }
    }
    // a big number with its unit and a caption under it
    component Hero: Column {
        property string v
        property string unit
        property string k
        property color tint: Theme.bright
        spacing: 0
        Row {
            spacing: Tokens.s1
            Txt { id: hv; role: "display"; font.pixelSize: Tokens.value; color: parent.parent.tint; text: parent.parent.v }
            Txt { anchors.baseline: hv.baseline; role: "label"; color: parent.parent.tint; text: parent.parent.unit }
        }
        Txt { role: "caption"; text: parent.k }
    }

    // ---------------- CPU
    Column {
        id: cpuCol
        width: Tokens.px(470)
        spacing: root.gap

        SubPanel {
            width: parent.width
            title: "CPU"
            sign: Theme.sign.system
            headerRight: Txt { role: "caption"; text: root.m.cpuModel.toUpperCase() }

            Column {
                width: parent.width
                spacing: Tokens.s5

                Row {
                    spacing: Tokens.s7
                    Hero { v: root.m.cpu; unit: "%"; k: "LOAD"; tint: root.m.cpu > 85 ? Theme.glitch : Theme.bright }
                    Hero { v: root.ghz(root.m.freqAvg); unit: "GHZ"; k: "AVERAGE CLOCK" }
                    Hero { v: root.m.cpuTemp; unit: "°C"; k: "PACKAGE"; tint: root.hot(root.m.cpuTemp, root.m.limits.cpu_temp || 100) ? Theme.glitch : Theme.bright }
                    Hero { v: (root.m.power["package-0"] || 0).toFixed(1); unit: "W"; k: "PACKAGE POWER" }
                }

                // load in cyan, package temperature as a coral line over it
                Item {
                    width: parent.width
                    height: Tokens.px(64)
                    Graph { anchors.fill: parent; values: root.m.cpuHistory; stroke: Theme.sign.system; fill: Qt.alpha(Theme.sign.system, 0.12) }
                    Graph { anchors.fill: parent; values: root.m.tempHistory; stroke: Theme.glitch; fill: "transparent" }
                    Txt { anchors.right: parent.right; y: 2; role: "caption"; text: "60 S · LOAD / TEMP" }
                }

                // one bar per thread, grouped by core, the core's temperature over each group
                Item {
                    width: parent.width
                    height: Tokens.px(118)
                    // from the topology, found once: the bars then update in place each second
                    readonly property var cores: {
                        const out = [];
                        root.m.threadInfo.forEach((t, n) => {
                            let c = out.find(o => o.core === t.core && o.type === t.type);
                            if (!c) {
                                c = { core: t.core, type: t.type, threads: [] };
                                out.push(c);
                            }
                            c.threads.push(n);
                        });
                        return out;
                    }
                    Row {
                        spacing: Tokens.s3
                        Repeater {
                            model: parent.parent.cores
                            Column {
                                id: core
                                required property var modelData
                                readonly property var temp: root.m.temps.find(t => t.group === "CPU" && t.label === "Core " + modelData.core)
                                spacing: Tokens.s1
                                Txt {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    role: "caption"
                                    color: core.temp && core.temp.value >= 85 ? Theme.glitch : Theme.fg
                                    text: core.temp ? core.temp.value + "°" : ""
                                }
                                Row {
                                    spacing: Tokens.s1
                                    Repeater {
                                        model: core.modelData.threads
                                        Column {
                                            required property int modelData
                                            readonly property var t: root.m.threads[modelData] ?? { util: 0, type: "P" }
                                            spacing: Tokens.s1
                                            Meter {
                                                anchors.horizontalCenter: parent.horizontalCenter
                                                // threads share the panel's width; gaps between cores are wider
                                                width: Math.floor((cpuCol.width - 2 * Tokens.s5 - 9 * Tokens.s3) / Math.max(1, root.m.threads.length)) - Tokens.s1
                                                vertical: true
                                                count: 12
                                                height: Tokens.px(64)
                                                thickness: 4
                                                value: parent.t.util
                                                color: core.modelData.type === "P" ? Theme.sign.system : Qt.alpha(Theme.sign.system, 0.6)
                                                hot: parent.t.util > 90
                                            }
                                        }
                                    }
                                }
                                Txt {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    role: "label"
                                    font.pixelSize: Tokens.tiny
                                    color: core.modelData.type === "P" ? Theme.sign.system : Theme.muted
                                    text: (root.m.hybrid ? core.modelData.type : "C") + core.modelData.core
                                }
                                // the core's clock: the faster of its threads
                                Txt {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    role: "caption"
                                    font.pixelSize: Tokens.tiny
                                    text: root.ghz(Math.max(...core.modelData.threads.map(n => root.m.threads[n]?.freq ?? 0)))
                                }
                            }
                        }
                    }
                }

                Grid {
                    width: parent.width
                    columns: 2
                    columnSpacing: Tokens.s6
                    rowSpacing: 0
                    readonly property real half: (width - columnSpacing) / 2
                    Line { width: parent.half; k: "LOAD AVG"; v: root.m.load.map(x => x.toFixed(2)).join("  ") }
                    Line { width: parent.half; k: "RUN / BLOCKED"; v: root.m.running + " / " + root.m.blocked; tint: root.m.blocked > 0 ? Theme.glitch : Theme.fg }
                    Line { width: parent.half; k: "THREADS"; v: root.m.threadsTotal }
                    Line { width: parent.half; k: "NEW PROC/S"; v: root.m.forkRate.toFixed(1) }
                    Line { width: parent.half; k: "CTX SWITCH/S"; v: Math.round(root.m.ctxtRate).toLocaleString(Qt.locale("C"), "f", 0) }
                    Line { width: parent.half; k: "IRQ/S"; v: Math.round(root.m.intrRate).toLocaleString(Qt.locale("C"), "f", 0) }
                    Line { width: parent.half; k: "GOVERNOR"; v: root.m.governor.toUpperCase() }
                    Line { width: parent.half; k: "EPP"; v: root.m.epp.toUpperCase().replace(/_/g, " ") }
                    Line { width: parent.half; visible: root.m.hasThrottle; k: "THROTTLED"; v: root.m.throttle.pkg + " PKG · " + root.m.throttle.core + " CORE"; tint: root.m.throttle.pkg + root.m.throttle.core > 0 ? Theme.glitch : Theme.fg }
                    Line { width: parent.half; k: "UPTIME"; v: root.m.uptime.toUpperCase() }
                }
            }
        }

        // pressure stall: time tasks spent waiting, the clearest sign of a machine that is struggling
        SubPanel {
            width: parent.width
            title: "PRESSURE"
            sign: Theme.sign.system
            headerRight: Txt { role: "caption"; text: "STALLED · LAST 10 S" }
            Column {
                width: parent.width
                BarLine { k: "CPU SOME"; v: (root.m.psi.cpu?.some ?? 0).toFixed(1) + "%"; value: (root.m.psi.cpu?.some ?? 0) * 2; warm: (root.m.psi.cpu?.some ?? 0) > 20 }
                BarLine { k: "MEMORY SOME"; v: (root.m.psi.memory?.some ?? 0).toFixed(1) + "%"; value: (root.m.psi.memory?.some ?? 0) * 2; warm: (root.m.psi.memory?.some ?? 0) > 10 }
                BarLine { k: "MEMORY FULL"; v: (root.m.psi.memory?.full ?? 0).toFixed(1) + "%"; value: (root.m.psi.memory?.full ?? 0) * 2; warm: (root.m.psi.memory?.full ?? 0) > 5 }
                BarLine { k: "IO SOME"; v: (root.m.psi.io?.some ?? 0).toFixed(1) + "%"; value: (root.m.psi.io?.some ?? 0) * 2; warm: (root.m.psi.io?.some ?? 0) > 20 }
                BarLine { k: "IO FULL"; v: (root.m.psi.io?.full ?? 0).toFixed(1) + "%"; value: (root.m.psi.io?.full ?? 0) * 2; warm: (root.m.psi.io?.full ?? 0) > 10 }
            }
        }
    }

    // ---------------- GPU and memory
    Column {
        id: midCol
        width: Tokens.px(380)
        spacing: root.gap

        SubPanel {
            width: parent.width
            title: "GPU"
            sign: Theme.sign.system
            headerRight: Txt { role: "caption"; text: (root.m.gpu.name || root.m.gpuName || root.m.gpuVendor).toUpperCase() }

            Column {
                width: parent.width
                spacing: Tokens.s4

                // asleep: say so, and why it stays that way
                Column {
                    visible: root.m.gpuAsleep || !root.m.gpuPath
                    width: parent.width
                    spacing: Tokens.s1
                    Txt { role: "display"; font.pixelSize: Tokens.value; color: Theme.muted; text: root.m.gpuPath ? "ASLEEP" : "NONE" }
                    Txt { width: parent.width; wrapMode: Text.WordWrap; role: "caption"; text: root.m.gpuPath ? "POWERED DOWN (D3). READING IT WOULD WAKE IT, SO THE MONITOR WAITS UNTIL SOMETHING ELSE DOES." : "NO DISCRETE GPU" }
                }

                Column {
                    visible: !root.m.gpuAsleep && root.m.gpuPath !== ""
                    width: parent.width
                    spacing: Tokens.s4
                    Row {
                        spacing: Tokens.s7
                        Hero { v: root.m.gpu.util ?? 0; unit: "%"; k: "LOAD" }
                        Hero { v: root.m.gpu.temp ?? 0; unit: "°C"; k: "TEMP"; tint: root.hot(root.m.gpu.temp ?? 0, root.m.limits.gpu_temp || 90) ? Theme.glitch : Theme.bright }
                        Hero { v: (root.m.gpu.watts ?? 0).toFixed(0); unit: "W"; k: "OF " + Math.round(root.m.gpu.limit ?? 0) + " W" }
                    }
                    Graph { width: parent.width; height: Tokens.px(44); values: root.m.gpuHistory; stroke: Theme.sign.system; fill: Qt.alpha(Theme.sign.system, 0.12) }
                    BarLine { k: "VRAM"; v: ((root.m.gpu.memUsed ?? 0) / 1024).toFixed(1) + " / " + ((root.m.gpu.memTotal ?? 0) / 1024).toFixed(0) + " G"; value: root.m.gpu.memTotal ? 100 * root.m.gpu.memUsed / root.m.gpu.memTotal : 0 }
                    Grid {
                        width: parent.width
                        columns: 2
                        columnSpacing: Tokens.s6
                        readonly property real half: (width - columnSpacing) / 2
                        Line { width: parent.half; k: "CORE"; v: (root.m.gpu.clock ?? 0) + " / " + (root.m.gpu.maxClock ?? 0) }
                        Line { width: parent.half; k: "MEMORY"; v: (root.m.gpu.memClock ?? 0) + " MHZ" }
                        Line { width: parent.half; k: "STATE"; v: root.m.gpu.pstate ?? "" }
                        Line { width: parent.half; k: "PCIE"; v: root.m.gpu.pcie ?? "" }
                        Line { width: parent.half; visible: root.m.gpuVendor === "nvidia"; k: "ENCODE"; v: (root.m.gpu.enc ?? 0) + "%" }
                        Line { width: parent.half; visible: root.m.gpuVendor === "nvidia"; k: "DECODE"; v: (root.m.gpu.dec ?? 0) + "%" }
                        Line { width: parent.half; visible: root.m.gpuVendor === "amd"; k: "HOTSPOT"; v: (root.m.gpu.hotspot ?? 0) + "°"; tint: root.hot(root.m.gpu.hotspot ?? 0, root.m.gpuCrit[1] || 110) ? Theme.glitch : Theme.fg }
                        Line { width: parent.half; visible: root.m.gpuVendor === "amd"; k: "VRAM TEMP"; v: (root.m.gpu.memTemp ?? 0) + "°"; tint: root.hot(root.m.gpu.memTemp ?? 0, root.m.gpuCrit[2] || 105) ? Theme.glitch : Theme.fg }
                        Line { width: parent.half; visible: root.m.gpuVendor === "amd"; k: "FAN"; v: (root.m.gpu.fan ?? 0) ? root.m.gpu.fan + " RPM" : "STOPPED" }
                    }
                    Column {
                        visible: root.m.gpuProcs.length > 0
                        width: parent.width
                        Txt { role: "heading"; text: "ON THE GPU" }
                        Repeater {
                            model: Math.min(4, root.m.gpuProcs.length)
                            Line { required property int index; readonly property var p: root.m.gpuProcs[index] ?? { name: "", mem: 0 }; k: p.name.toUpperCase(); v: p.mem + " MIB" }
                        }
                    }
                }

                Rule { width: parent.width; visible: root.m.igpu !== "" }
                BarLine {
                    visible: root.m.igpu !== ""
                    k: "INTEGRATED"
                    v: root.m.igpuFreq + " MHZ"
                    value: root.m.igpuMax ? 100 * root.m.igpuFreq / root.m.igpuMax : 0
                }
            }
        }

        SubPanel {
            width: parent.width
            title: "MEMORY"
            sign: Theme.sign.memory
            headerRight: Txt { role: "caption"; text: root.m.gib(root.m.mem.total ?? 0) + " GIB" }

            Column {
                width: parent.width
                spacing: Tokens.s4
                Row {
                    spacing: Tokens.s7
                    Hero { v: root.m.gib(root.m.mem.used ?? 0); unit: "GIB"; k: "IN USE"; tint: Theme.sign.memory }
                    Hero { v: root.m.gib(root.m.mem.available ?? 0); unit: "GIB"; k: "AVAILABLE" }
                }
                Graph { width: parent.width; height: Tokens.px(44); values: root.m.memHistory; stroke: Theme.sign.memory; fill: Qt.alpha(Theme.sign.memory, 0.12) }
                Column {
                    width: parent.width
                    readonly property real t: Math.max(1, root.m.mem.total ?? 1)
                    BarLine { k: "USED"; tint: Theme.sign.memory; v: root.m.gib(root.m.mem.used ?? 0) + " G"; value: 100 * (root.m.mem.used ?? 0) / parent.t; warm: (root.m.mem.used ?? 0) / parent.t > 0.9 }
                    BarLine { k: "CACHE"; tint: Theme.sign.memory; v: root.m.gib(root.m.mem.cached ?? 0) + " G"; value: 100 * (root.m.mem.cached ?? 0) / parent.t }
                    BarLine { k: "SHARED"; tint: Theme.sign.memory; v: root.m.gib(root.m.mem.shared ?? 0) + " G"; value: 100 * (root.m.mem.shared ?? 0) / parent.t }
                    BarLine { k: "DIRTY"; tint: Theme.sign.memory; v: ((root.m.mem.dirty ?? 0) / 1024).toFixed(0) + " M"; value: 100 * (root.m.mem.dirty ?? 0) / parent.t }
                    BarLine {
                        k: "SWAP"
                        tint: Theme.sign.memory
                        v: root.m.gib(root.m.mem.swapUsed ?? 0) + " / " + root.m.gib(root.m.mem.swapTotal ?? 0) + " G"
                        value: root.m.mem.swapTotal ? 100 * root.m.mem.swapUsed / root.m.mem.swapTotal : 0
                        warm: root.m.mem.swapTotal > 0 && root.m.mem.swapUsed / root.m.mem.swapTotal > 0.5
                    }
                }
            }
        }
    }

    // ---------------- thermals, power, storage, network
    Column {
        id: sideCol
        width: Tokens.px(400)
        spacing: root.gap

        SubPanel {
            width: parent.width
            title: "THERMALS"
            sign: Theme.sign.system
            headerRight: Txt { role: "caption"; text: "°C · BAR TO LIMIT" }
            Column {
                width: parent.width
                readonly property var cores: root.m.temps.filter(t => t.group === "CPU" && t.label.startsWith("Core"))
                readonly property var hottest: cores.reduce((a, b) => !a || b.value > a.value ? b : a, null)
                // the CPU's package and hottest core here; every core shows in the CPU panel
                // a sensor that reads 0 is off (Wi-Fi with the link down) rather than cold
                readonly property var rows: root.m.temps.filter(t => t.value > 0 && (t.group !== "CPU" || !t.label.startsWith("Core")))
                    .concat(hottest ? [Object.assign({}, hottest, { label: "HOTTEST " + hottest.label })] : [])
                    .concat(!root.m.gpuAsleep && root.m.gpu.temp ? [root.m.gpuVendor === "amd"
                        ? { group: "GPU", label: "Junction", value: root.m.gpu.hotspot, crit: root.m.gpuCrit[1] || 110 }
                        : { group: "GPU", label: "NVIDIA", value: root.m.gpu.temp, crit: root.m.limits.gpu_temp || 90 }] : [])
                    .sort((a, b) => b.value - a.value)
                Repeater {
                    id: therm
                    model: parent.rows.length
                    BarLine {
                        required property int index
                        readonly property var modelData: therm.parent.rows[index] ?? { group: "", label: "", value: 0, crit: 0 }
                        readonly property int limit: modelData.crit || (modelData.group === "CPU" ? root.m.limits.cpu_temp || 100 : 90)
                        labelWidth: Tokens.px(170)
                        k: modelData.group === "NVME" ? modelData.label.replace(" ", " · ").toUpperCase()
                            : modelData.group + " · " + modelData.label.replace(/Package id 0/, "PACKAGE").toUpperCase()
                        v: modelData.value + "°"
                        value: 100 * modelData.value / limit
                        warm: root.hot(modelData.value, limit)
                    }
                }
            }
        }

        SubPanel {
            width: parent.width
            title: "POWER & COOLING"
            sign: Theme.sign.power
            headerRight: Txt { role: "caption"; text: (root.m.bat.status ?? "").toUpperCase() }
            Grid {
                width: parent.width
                columns: 2
                columnSpacing: Tokens.s6
                readonly property real half: (width - columnSpacing) / 2
                Line { width: parent.half; k: "CPU PACKAGE"; v: (root.m.power["package-0"] || 0).toFixed(1) + " W" }
                // AMD has no uncore domain
                Line { width: parent.half; k: root.m.rapl.some(r => r.name === "uncore") ? "CORES / UNCORE" : "CORES"; v: (root.m.power.core || 0).toFixed(1) + (root.m.rapl.some(r => r.name === "uncore") ? " / " + (root.m.power.uncore || 0).toFixed(1) : " W") }
                Line { width: parent.half; visible: root.m.battery !== ""; k: "BATTERY"; v: (root.m.bat.capacity ?? 0) + "% · " + (root.m.bat.watts ?? 0).toFixed(1) + " W" }
                Line { width: parent.half; visible: root.m.battery !== ""; k: "HEALTH"; v: (root.m.bat.health ?? 0) + "% · " + (root.m.bat.cycles ?? 0) + " CYC" }
                Line { width: parent.half; visible: root.m.profile !== ""; k: "PROFILE"; v: root.m.profile.toUpperCase().replace(/-/g, " "); tint: Theme.sign.power }
                // ideapad's fan modes, from the kernel's documentation of fan_mode
                Line { width: parent.half; visible: root.m.fanPath !== ""; k: "FAN MODE"; v: ({ "0": "AUTO", "1": "STANDARD", "2": "DUST CLEAN", "4": "MAX COOLING" })[root.m.fanMode] ?? root.m.fanMode }
                Line { width: parent.half; visible: root.m.limits.ppt_pl1_spl !== undefined; k: "CPU PL1 / PL2"; v: (root.m.limits.ppt_pl1_spl ?? 0) + " / " + (root.m.limits.ppt_pl2_sppt ?? 0) + " W" }
                Line { width: parent.half; visible: root.m.limits.gpu_nv_ctgp !== undefined; k: "GPU TGP"; v: (root.m.limits.gpu_nv_ctgp ?? 0) + " W" }
                Line { width: parent.half; visible: root.m.limits.cpu_temp !== undefined; k: "CPU / GPU LIMIT"; v: (root.m.limits.cpu_temp ?? 0) + "° / " + (root.m.limits.gpu_temp ?? 0) + "°" }
                Repeater {
                    model: root.m.fans
                    Line { required property var modelData; required property int index; width: parent.half; k: modelData.label.toUpperCase().replace(/_/g, " "); v: (root.m.fanRpm[index] ?? 0) + " RPM" }
                }
                Line { width: parent.half; visible: root.m.fans.length === 0 && root.m.fanPath === ""; k: "FAN SPEED"; v: "NOT EXPOSED"; tint: Theme.muted }
            }
        }

        SubPanel {
            width: parent.width
            title: "STORAGE"
            sign: Theme.sign.system
            headerRight: Txt { role: "caption"; text: root.m.failed + root.m.failedUser > 0 ? (root.m.failed + root.m.failedUser) + " FAILED UNITS" : "NO FAILED UNITS"; color: root.m.failed + root.m.failedUser > 0 ? Theme.glitch : Theme.muted }
            Column {
                width: parent.width
                Repeater {
                    model: root.m.disks.length
                    Line {
                        required property int index
                        readonly property var modelData: root.m.diskRates[index] ?? { name: "", temp: 0, read: 0, write: 0 }
                        k: modelData.name.toUpperCase() + (modelData.temp ? " · " + modelData.temp + "°" : "")
                        v: "R " + root.m.bytes(modelData.read) + "  W " + root.m.bytes(modelData.write)
                    }
                }
                Repeater {
                    model: root.m.storage
                    BarLine {
                        required property var modelData
                        k: modelData.mount
                        v: modelData.used + " / " + modelData.size
                        value: modelData.pct
                        warm: modelData.pct > 90
                    }
                }
            }
        }

        SubPanel {
            width: parent.width
            title: "NETWORK"
            sign: Theme.sign.network
            Column {
                width: parent.width
                spacing: Tokens.s3
                // the HUD's trace: download above the axis, upload below, so they never overlap
                NetTrace {
                    width: parent.width
                    down: root.m.rxHistory
                    up: root.m.txHistory
                    rateIn: root.m.rx
                    rateOut: root.m.tx
                    sign: Theme.sign.network
                }
                Repeater {
                    model: Math.min(4, root.m.nets.length)
                    Line {
                        required property int index
                        readonly property var modelData: root.m.nets[index] ?? { name: "", rx: 0, tx: 0 }
                        k: modelData.name.toUpperCase()
                        v: "↓ " + root.m.bytes(modelData.rx) + "  ↑ " + root.m.bytes(modelData.tx)
                    }
                }
            }
        }
    }

    // ---------------- processes
    Processes {
        width: Tokens.px(460)
        height: root.colHeight
    }
}
