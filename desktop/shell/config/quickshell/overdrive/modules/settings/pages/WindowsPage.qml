// Window look in Hyprland and WezTerm: opacity, effects, layout and per-app overrides, previewed live and saved to shell.json
import QtQuick
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var w: WindowStyle.w
    // open apps without an override yet, as buttons to add one
    readonly property var openApps: ToplevelManager.toplevels.values.map(t => t.appId).filter((id, i, all) => id && all.indexOf(id) === i && !w.apps.some(a => a.name === id)).slice(0, 8)

    function pct(v) {
        return Math.round(v * 100) + "%";
    }

    function addApp(name) {
        name = name.trim();
        if (name === "" || w.apps.some(a => a.name === name))
            return;
        const exact = "^(" + name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")$";
        w.apps = w.apps.concat([{ name: name, class: exact, opacity: 1.0, opaque: false }]);
    }

    function setApp(index, change) {
        const apps = w.apps.slice();
        apps[index] = Object.assign({}, apps[index], change);
        w.apps = apps;
    }

    // a slider over [0, max]: whole numbers for pixels, two decimals otherwise; never below min
    component Level: Slider {
        property real current: 0
        property real min: 0
        property real max: 1
        property bool whole: false
        signal picked(real value)

        width: 260
        height: 14
        count: 30
        value: current / max * 100
        onMoved: v => {
            const raw = Math.max(min, v / 100 * max);
            picked(whole ? Math.round(raw) : Math.round(raw * 100) / 100);
        }
    }

    SettingsSection {
        title: "OPACITY"

        SettingRow {
            label: "FOCUSED WINDOW"
            description: root.pct(root.w.focused) + ". Fades the whole window, text included."
            Level { current: root.w.focused; min: 0.3; onPicked: v => root.w.focused = v }
        }

        SettingRow {
            label: "UNFOCUSED WINDOWS"
            description: root.pct(root.w.unfocused)
            Level { current: root.w.unfocused; min: 0.3; onPicked: v => root.w.unfocused = v }
        }

        SettingRow {
            label: "TERMINAL BACKGROUND"
            description: root.pct(root.w.terminal) + ". WezTerm's background only; text stays solid."
            Level { current: root.w.terminal; onPicked: v => root.w.terminal = v }
        }

        SettingRow {
            label: "DIM UNFOCUSED"
            description: root.w.dim > 0 ? "Darken other windows by " + root.pct(root.w.dim) + " so the focused one stands out." : "Off"
            Level { current: root.w.dim; max: 0.5; onPicked: v => root.w.dim = v }
        }
    }

    SettingsSection {
        title: "EFFECTS"

        SettingRow {
            label: "FOCUS GLOW"
            description: "A neon halo around the focused window."
            Toggle { on: root.w.glow; onToggled: root.w.glow = !root.w.glow }
        }

        SettingRow {
            label: "BLUR"
            description: "Blur the wallpaper behind see-through windows and panels."
            Toggle { on: root.w.blur; onToggled: root.w.blur = !root.w.blur }
        }

        SettingRow {
            label: "SHADOWS"
            description: "A dark shadow under every window. Game mode turns glow, blur and shadows off while it is on."
            Toggle { on: root.w.shadow; onToggled: root.w.shadow = !root.w.shadow }
        }
    }

    SettingsSection {
        title: "LAYOUT"

        SettingRow {
            label: "GAPS BETWEEN WINDOWS"
            description: root.w.gapsIn + " px"
            Level { current: root.w.gapsIn; max: 30; whole: true; onPicked: v => root.w.gapsIn = v }
        }

        SettingRow {
            label: "GAPS AT SCREEN EDGES"
            description: root.w.gapsOut + " px. Applies a moment after you stop."
            Level { current: root.w.gapsOut; max: 40; whole: true; onPicked: v => root.w.gapsOut = v }
        }

        SettingRow {
            label: "BORDER THICKNESS"
            description: root.w.border > 0 ? root.w.border + " px" : "No border"
            Level { current: root.w.border; max: 6; whole: true; onPicked: v => root.w.border = v }
        }
    }

    SettingsSection {
        title: "APP OVERRIDES : " + root.w.apps.length

        Note {
            width: parent.width
            wrapMode: Text.Wrap
            text: "Give an app its own opacity, scaled from the values above, or keep it solid. Changes apply a moment after you stop."
        }

        Repeater {
            model: root.w.apps

            SettingRow {
                id: app

                required property var modelData
                required property int index

                label: modelData.name.toUpperCase()
                description: modelData.opaque ? "Always solid" : root.pct(modelData.opacity) + " of the window opacity"

                Row {
                    spacing: 10

                    Level {
                        width: 180
                        dim: app.modelData.opaque
                        current: app.modelData.opacity
                        min: 0.3
                        onPicked: v => root.setApp(app.index, { opacity: v })
                    }

                    Toggle {
                        label: "SOLID"
                        on: app.modelData.opaque
                        onToggled: root.setApp(app.index, { opaque: !app.modelData.opaque })
                    }

                    Button {
                        text: "REMOVE"
                        danger: true
                        onClicked: root.w.apps = root.w.apps.filter((_, i) => i !== app.index)
                    }
                }
            }
        }

        Row {
            spacing: 8

            Field {
                id: newApp
                width: 260
                hint: "WINDOW CLASS, E.G. ZEN"
                onAccepted: t => { root.addApp(t); text = ""; }
            }

            Button {
                text: "ADD"
                primary: true
                onClicked: { root.addApp(newApp.text); newApp.text = ""; }
            }
        }

        Flow {
            visible: root.openApps.length > 0
            width: parent.width
            spacing: 6

            Note { text: "OPEN NOW:"; height: 22; verticalAlignment: Text.AlignVCenter }

            Repeater {
                model: root.openApps

                Button {
                    required property string modelData
                    text: modelData
                    onClicked: root.addApp(modelData)
                }
            }
        }
    }

    SettingsSection {
        title: "DEFAULTS"

        SettingRow {
            label: "RESET THE WINDOW LOOK"
            description: "Put opacity, effects and layout back to their defaults. App overrides stay."
            Button { text: "RESET"; danger: true; onClicked: WindowStyle.reset() }
        }
    }
}
