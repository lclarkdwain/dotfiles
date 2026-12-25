// Keyboard layout, clock format and the weather location
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: readLayout.running || layouts.running

    property string layout: ""

    function setZones(text) {
        Config.clock.zones = text.split(",").map(s => s.trim()).filter(s => s !== "");
    }
    property var known: []
    property string status: ""

    Component.onCompleted: {
        readLayout.running = true;
        layouts.running = true;
    }

    Process {
        id: readLayout
        command: ["sh", "-c", "hyprctl -j getoption input:kb_layout | jq -r .str"]
        stdout: StdioCollector {
            onStreamFinished: {
                root.layout = text.trim().split("\n")[0];
                layoutField.text = root.layout;
            }
        }
    }

    Process {
        id: layouts
        command: ["localectl", "list-x11-keymap-layouts"]
        stdout: StdioCollector {
            onStreamFinished: root.known = text.trim().split("\n")
        }
    }

    // show the layout Hyprland really has
    onActed: readLayout.running = true

    // a wrong layout crashes Hyprland, so only accept names the system knows
    function applyLayout(value) {
        const names = value.split(",").map(s => s.trim()).filter(s => s);
        const bad = names.filter(n => !root.known.includes(n));
        if (!names.length || bad.length) {
            status = "UNKNOWN LAYOUT: " + (bad.join(", ") || "EMPTY").toUpperCase();
            return;
        }
        status = "";
        const l = names.join(",");
        Config.input.layout = l;
        act("KEYBOARD LAYOUT " + l.toUpperCase(), ["hyprctl", "eval", `hl.config({ input = { kb_layout = "${l}" } })`]);
    }

    SettingsSection {
        title: "KEYBOARD"

        SettingRow {
            label: "LAYOUT"
            description: "XKB layout name, comma-separated for several (us,de). Applied at once and kept on this machine. Checked against the system list, since a wrong name would crash Hyprland."

            Row {
                spacing: 8

                Field {
                    id: layoutField
                    width: 160
                    hint: "us"
                    onAccepted: t => root.applyLayout(t)
                }

                Button {
                    text: "APPLY"
                    busy: root.acting
                    enabled: !root.acting
                    primary: true
                    onClicked: root.applyLayout(layoutField.text)
                }
            }
        }

        Note {
            visible: root.status !== ""
            text: root.status
            color: Theme.warn
        }
    }

    SettingsSection {
        title: "CLOCK"

        SettingRow {
            label: "12-HOUR CLOCK"
            description: "AM/PM time in the bar, dashboard and lock screen. Off: 24-hour."

            Toggle { on: Config.clock.twelveHour; onToggled: Config.clock.twelveHour = !Config.clock.twelveHour }
        }

        SettingRow {
            label: "WORLD TIME"
            description: "Zones Today shows beside yours, comma separated, as in Europe/London or Asia/Tokyo."

            Row {
                spacing: 8

                Field {
                    id: zonesField
                    width: 320
                    hint: "UTC, EUROPE/LONDON"
                    text: Config.clock.zones.join(", ")
                    onAccepted: t => root.setZones(t)
                }

                Button {
                    text: "SET"
                    primary: true
                    onClicked: root.setZones(zonesField.text)
                }
            }
        }
    }

    SettingsSection {
        title: "WEATHER"

        SettingRow {
            label: "CITY"
            description: Weather.ready ? "Showing " + Redact.mask(Weather.place) + ". Only this city is sent to Open-Meteo." : Weather.error !== "" ? Weather.error : "Used for the dashboard's weather. Only this city is sent to Open-Meteo."

            Row {
                spacing: 8

                Field {
                    id: cityField
                    width: 220
                    hint: "CITY NAME"
                    secret: true
                    text: Config.weather.city
                    onAccepted: t => Config.weather.city = t.trim()
                }

                Button {
                    text: "SET"
                    primary: true
                    onClicked: Config.weather.city = cityField.text.trim()
                }
            }
        }

        SettingRow {
            label: "FAHRENHEIT"
            description: "Temperatures in °F and wind in mph. Off: °C and km/h."

            Toggle { on: Config.weather.fahrenheit; onToggled: Config.weather.fahrenheit = !Config.weather.fahrenheit }
        }
    }
}
