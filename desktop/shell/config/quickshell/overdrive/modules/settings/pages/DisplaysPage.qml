// Screens and input. A screen change applies at once and asks to be kept: unanswered, it reverts after 15
// seconds, so a mode the screen cannot show undoes itself. Kept changes are overrides in shell.json, keyed by
// the screen's description and holding only what was changed; Hyprland lays them over the rule the config and
// extensions set for that screen (lib/shell.lua), so the rest stays theirs.
// Input settings apply live and are read by Hyprland at load.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: list.running

    // hyprctl monitors all: every connected screen, disabled ones included
    property var screens: []
    // the change waiting to be kept: { desc, name, before, after, patch }; patch is only what was changed
    property var pending: null
    property int countdown: 0

    readonly property var overrides: Config.displays.overrides || ({})
    readonly property int enabledCount: screens.filter(s => !s.disabled).length

    // a screen's current settings in the shape the overrides use
    function stateOf(s) {
        return s.disabled ? { disabled: true } : {
            mode: s.width + "x" + s.height + "@" + s.refreshRate.toFixed(2),
            position: s.x + "x" + s.y,
            scale: s.scale
        };
    }

    function lua(desc, m) {
        const q = v => JSON.stringify(String(v));
        return m.disabled ? `hl.monitor({ output = ${q("desc:" + desc)}, disabled = true })`
            : `hl.monitor({ output = ${q("desc:" + desc)}, mode = ${q(m.mode)}, position = ${q(m.position)}, scale = ${Number(m.scale)} })`;
    }

    function apply(desc, m) {
        Quickshell.execDetached(["hyprctl", "eval", lua(desc, m)]);
        reload.restart();
    }

    function change(s, patch) {
        if (patch.disabled && !s.disabled && enabledCount <= 1)
            return;
        // a change on top of one still pending keeps the first one's "before"
        const same = pending && pending.desc === s.description;
        const before = same ? pending.before : stateOf(s);
        const after = Object.assign({}, same ? pending.after : (before.disabled ? { mode: "preferred", position: "auto", scale: 1 } : before), patch);
        if (!patch.disabled)
            delete after.disabled;
        const changed = Object.assign({}, same ? pending.patch : {}, patch);
        if (pending && !same)
            revert();
        pending = { desc: s.description, name: s.name, before: before, after: after, patch: changed };
        countdown = 15;
        tick.restart();
        apply(s.description, after);
    }

    function keep() {
        const o = Object.assign({}, overrides);
        const m = Object.assign({}, o[pending.desc] || {}, pending.patch, { name: pending.name });
        if (!m.disabled)
            delete m.disabled;
        // turning a screen back on with nothing else changed leaves no override
        if (Object.keys(m).length === 1)
            delete o[pending.desc];
        else
            o[pending.desc] = m;
        Config.displays.overrides = o;
        pending = null;
        tick.stop();
    }

    function revert() {
        if (!pending)
            return;
        apply(pending.desc, pending.before);
        pending = null;
        tick.stop();
    }

    // drop a screen's override; a reload brings back the extensions' layout for it
    function reset(desc) {
        const o = Object.assign({}, overrides);
        delete o[desc];
        Config.displays.overrides = o;
        Quickshell.execDetached(["sh", "-c", "sleep 0.5; hyprctl reload"]);
        reload.restart();
    }

    function applyInput() {
        const i = Config.input;
        Quickshell.execDetached(["hyprctl", "eval", `hl.config({ input = { repeat_delay = ${i.repeatDelay}, repeat_rate = ${i.repeatRate}, sensitivity = ${i.sensitivity}, accel_profile = "${i.accel === "flat" ? "flat" : "adaptive"}", touchpad = { natural_scroll = ${i.naturalScroll}, tap_to_click = ${i.tapToClick}, disable_while_typing = ${i.disableWhileTyping}, scroll_factor = ${i.scrollFactor} } } })`]);
    }

    Component.onCompleted: list.running = true
    // leaving the page answers an open question with "revert"
    Component.onDestruction: {
        revert();
        if (inputApply.running)
            applyInput();
    }

    Process {
        id: list
        command: ["hyprctl", "monitors", "all", "-j"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    root.screens = JSON.parse(text);
                } catch (e) {}
            }
        }
    }
    // the new layout, once Hyprland has settled on it
    Timer {
        id: reload
        interval: 1200
        onTriggered: list.running = true
    }
    Timer {
        id: tick
        interval: 1000
        repeat: true
        onTriggered: {
            root.countdown -= 1;
            if (root.countdown <= 0)
                root.revert();
        }
    }
    Timer {
        id: inputApply
        interval: 300
        onTriggered: root.applyInput()
    }

    pinned: pending !== null ? Tokens.px(52) + 8 : 0

    // the question, pinned over the page: it must be answered from wherever the change was made
    Rectangle {
        parent: root
        z: 3
        visible: root.pending !== null
        width: root.width - 12
        height: Tokens.px(52)
        color: Qt.tint(Theme.mantle, Qt.alpha(Theme.glitch, 0.12))
        border.color: Theme.glitch

        Txt {
            x: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            role: "body"
            font.bold: true
            color: Theme.bright
            text: "KEEP THESE DISPLAY SETTINGS?  REVERTING IN " + root.countdown
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8
            Button { text: "KEEP"; primary: true; onClicked: root.keep() }
            Button { text: "REVERT"; onClicked: root.revert() }
        }
    }

    Repeater {
        model: root.screens

        SettingsSection {
            id: screen
            required property var modelData
            readonly property var s: modelData
            readonly property bool overridden: root.overrides[s.description] !== undefined
            // resolutions in the order Hyprland lists them (best first), and the rates for the current one
            readonly property var modes: (s.availableModes || []).map(m => m.replace(/Hz$/, ""))
            readonly property var sizes: modes.map(m => m.split("@")[0]).filter((v, i, a) => a.indexOf(v) === i)
            readonly property string size: s.width + "x" + s.height
            readonly property var rates: modes.filter(m => m.startsWith(size + "@")).map(m => m.split("@")[1])

            title: s.name + "  ·  " + (s.make || s.description)

            SettingRow {
                label: "ON"
                description: screen.s.disabled ? "Off. Its workspaces moved to the other screens." : root.enabledCount <= 1 ? "The only screen on; it cannot be turned off." : "Turn this screen off without unplugging it."
                Toggle {
                    on: !screen.s.disabled
                    onToggled: root.change(screen.s, { disabled: !screen.s.disabled })
                }
            }

            SettingRow {
                visible: !screen.s.disabled
                label: "RESOLUTION"
                description: screen.size + " now."
                Flow {
                    width: Math.min(implicitWidth, Tokens.px(460))
                    spacing: 6
                    Repeater {
                        model: screen.sizes
                        Button {
                            required property string modelData
                            text: modelData
                            primary: modelData === screen.size
                            // the best rate this resolution offers
                            onClicked: root.change(screen.s, { mode: screen.modes.find(m => m.startsWith(modelData + "@")) })
                        }
                    }
                }
            }

            SettingRow {
                visible: !screen.s.disabled && screen.rates.length > 1
                label: "REFRESH RATE"
                description: screen.s.refreshRate.toFixed(0) + " Hz now."
                Row {
                    spacing: 6
                    Repeater {
                        model: screen.rates
                        Button {
                            required property string modelData
                            // 59.94 and 60.00 would both read 60
                            text: (screen.rates.filter(r => Math.round(r) === Math.round(modelData)).length > 1 ? parseFloat(modelData).toFixed(2) : Math.round(modelData)) + " HZ"
                            primary: Math.abs(parseFloat(modelData) - screen.s.refreshRate) < 0.02
                            onClicked: root.change(screen.s, { mode: screen.size + "@" + modelData })
                        }
                    }
                }
            }

            SettingRow {
                visible: !screen.s.disabled
                label: "SCALE"
                description: "Larger makes everything bigger. " + screen.s.scale + "x now."
                Row {
                    spacing: 6
                    Repeater {
                        model: [1, 1.25, 1.5, 2]
                        Button {
                            required property real modelData
                            text: modelData + "X"
                            primary: Math.abs(screen.s.scale - modelData) < 0.01
                            onClicked: root.change(screen.s, { scale: modelData })
                        }
                    }
                }
            }

            SettingRow {
                visible: !screen.s.disabled && root.screens.length > 1
                label: "POSITION"
                description: "Where it sits beside the others. At " + screen.s.x + ", " + screen.s.y + " now."
                Row {
                    spacing: 6
                    Repeater {
                        model: [["LEFT", "auto-left"], ["RIGHT", "auto-right"], ["ABOVE", "auto-up"], ["BELOW", "auto-down"]]
                        Button {
                            required property var modelData
                            text: modelData[0]
                            onClicked: root.change(screen.s, { position: modelData[1] })
                        }
                    }
                }
            }

            SettingRow {
                visible: screen.overridden
                label: "YOUR OVERRIDE"
                description: "Settings changed this screen. Reset hands it back to the layout your config and extensions set."
                Button { text: "RESET"; onClicked: root.reset(screen.s.description) }
            }
        }
    }

    SettingsSection {
        title: "KEYBOARD"

        SettingRow {
            label: "REPEAT DELAY"
            description: Config.input.repeatDelay + " ms before a held key starts repeating."
            Level { current: Config.input.repeatDelay; min: 100; max: 1000; whole: true; onPicked: v => { Config.input.repeatDelay = v; inputApply.restart(); } }
        }

        SettingRow {
            label: "REPEAT RATE"
            description: Config.input.repeatRate + " repeats a second while a key is held."
            Level { current: Config.input.repeatRate; min: 10; max: 80; whole: true; onPicked: v => { Config.input.repeatRate = v; inputApply.restart(); } }
        }
    }

    SettingsSection {
        title: "MOUSE"

        SettingRow {
            label: "POINTER SPEED"
            description: (Config.input.sensitivity > 0 ? "+" : "") + Config.input.sensitivity.toFixed(2) + ", from -1 to 1; 0 is the device's own speed."
            Level { current: Config.input.sensitivity + 1; max: 2; onPicked: v => { Config.input.sensitivity = Math.round((v - 1) * 100) / 100; inputApply.restart(); } }
        }

        SettingRow {
            label: "ACCELERATION"
            description: "Adaptive speeds the pointer up with faster moves; flat keeps it even, which some prefer for games."
            Row {
                spacing: 6
                Repeater {
                    model: ["adaptive", "flat"]
                    Button {
                        required property string modelData
                        text: modelData.toUpperCase()
                        primary: Config.input.accel === modelData
                        onClicked: { Config.input.accel = modelData; inputApply.restart(); }
                    }
                }
            }
        }
    }

    SettingsSection {
        title: "TOUCHPAD"

        SettingRow {
            label: "NATURAL SCROLLING"
            description: "Content follows your fingers, as on a phone."
            Toggle { on: Config.input.naturalScroll; onToggled: { Config.input.naturalScroll = !Config.input.naturalScroll; inputApply.restart(); } }
        }

        SettingRow {
            label: "TAP TO CLICK"
            description: "A light tap clicks; two fingers right-click."
            Toggle { on: Config.input.tapToClick; onToggled: { Config.input.tapToClick = !Config.input.tapToClick; inputApply.restart(); } }
        }

        SettingRow {
            label: "DISABLE WHILE TYPING"
            description: "Ignore the touchpad for a moment after each key, so a palm does not move the pointer."
            Toggle { on: Config.input.disableWhileTyping; onToggled: { Config.input.disableWhileTyping = !Config.input.disableWhileTyping; inputApply.restart(); } }
        }

        SettingRow {
            label: "SCROLL SPEED"
            description: Config.input.scrollFactor.toFixed(2) + "x."
            Level { current: Config.input.scrollFactor; min: 0.1; max: 2; onPicked: v => { Config.input.scrollFactor = v; inputApply.restart(); } }
        }
    }
}
