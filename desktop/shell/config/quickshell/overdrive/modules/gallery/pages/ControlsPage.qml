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
        title: "BUTTON"
        note: page.usesOf(["Button"])
        mode: page.mode
        Sample { label: "IDLE"; Button { text: "APPLY" } }
        Sample { label: "PRIMARY"; Button { text: "SAVE"; primary: true } }
        Sample { label: "DANGER"; Button { text: "REMOVE"; danger: true } }
        Sample { label: "DISABLED"; Button { text: "APPLY"; enabled: false } }
    }

    Specimen {
        title: "ACTIONBUTTON · RUNS A JOB"
        note: "NEW · REPLACES PER-PAGE BUSY FLAGS"
        mode: page.mode

        Sample {
            label: "LOOPS: WORKING → DONE"
            ActionButton {
                width: Tokens.px(340)
                job: okJob
                text: "UPDATE"
                primary: true
                command: ["sh", "-c", "for i in 1 2 3 4 5; do echo step $i of 5; sleep 0.5; done"]
            }
        }

        Sample {
            label: "LOOPS: WORKING → FAILED"
            ActionButton {
                width: Tokens.px(340)
                job: failJob
                text: "SYNC"
                command: ["sh", "-c", "echo resolving mirrors; sleep 1; echo 'error: failed to sync: mirror unreachable' >&2; sleep 0.6; exit 1"]
            }
        }

        Sample {
            label: "KNOWN PROGRESS"
            ActionButton {
                width: Tokens.px(340)
                job: stepJob
                text: "INSTALL"
                command: ["sh", "-c", "for i in 10 30 55 80 100; do echo $i; sleep 0.4; done"]
            }
        }
    }

    // the demo jobs re-run every few seconds, so their states can be judged moving
    Job { id: okJob; name: "demo update" }
    Job { id: failJob; name: "demo sync" }
    Job {
        id: stepJob
        name: "demo install"
        onLine: text => { const n = parseInt(text); if (!isNaN(n)) progress = n; }
    }

    Timer {
        interval: 5000
        repeat: true
        running: page.visible
        triggeredOnStart: true
        onTriggered: {
            okJob.run(["sh", "-c", "for i in 1 2 3 4 5; do echo step $i of 5; sleep 0.5; done"]);
            failJob.run(["sh", "-c", "echo resolving mirrors; sleep 1; echo 'error: failed to sync: mirror unreachable' >&2; sleep 0.6; exit 1"]);
            stepJob.run(["sh", "-c", "for i in 10 30 55 80 100; do echo $i; sleep 0.4; done"]);
        }
    }

    Specimen {
        title: "SWITCH"
        note: page.usesOf(["Toggle"])
        mode: page.mode
        Sample { label: "OFF"; Switch { on: false; onToggled: on = !on } }
        Sample { label: "ON"; Switch { on: true; onToggled: on = !on } }
        Sample { label: "WITH LABEL"; Switch { label: "GLITCH"; on: true; onToggled: on = !on } }
        Sample { label: "DISABLED"; Switch { on: false; enabled: false } }
        legacy: [
            Sample { label: "TOGGLE"; Toggle { label: "GLITCH"; on: true } }
        ]
    }

    Specimen {
        title: "TILE"
        note: page.usesOf(["QuickToggle"])
        mode: page.mode
        Sample { label: "OFF"; Tile { glyph: "󰖩"; label: "WI-FI"; sign: Theme.sign.network; onToggled: on = !on } }
        Sample { label: "ON"; Tile { glyph: "󰂯"; label: "BLUETOOTH"; on: true; sign: Theme.sign.network; onToggled: on = !on } }
        Sample { label: "BUSY"; Tile { glyph: "󰖂"; label: "VPN"; busy: true; sign: Theme.sign.network } }
        Sample { label: "UNAVAILABLE"; Tile { glyph: "󰒲"; label: "KEEP AWAKE"; available: false; sign: Theme.sign.power } }
        legacy: [
            Sample { label: "QUICKTOGGLE"; QuickToggle { glyph: "󰂯"; label: "BLUETOOTH"; on: true; sign: Theme.sign.network } }
        ]
    }

    Specimen {
        title: "SLIDER · FIELD · TABS"
        note: page.usesOf(["Slider", "Field", "Tabs"])
        mode: page.mode
        Sample { label: "SLIDER"; Slider { value: 65; on: Theme.sign.audio; onMoved: v => value = v } }
        Sample { label: "FIELD"; Field { width: Tokens.px(220); hint: "search…" } }
        Sample { label: "TABS"; Tabs { labels: ["OVERVIEW", "MEDIA", "WEATHER"]; onPicked: i => current = i } }
    }

    Specimen {
        title: "ENTRY · ONE ROW FOR LISTS AND SETTINGS"
        note: page.usesOf(["SettingRow", "ListRow"])
        mode: page.mode

        Sample {
            label: "SETTING"
            Column {
                width: Tokens.px(460)
                Entry { label: "NIGHT LIGHT"; description: "Warmer colours after sunset"; Switch { on: true; onToggled: on = !on } }
                Entry { label: "PANEL TRANSPARENCY"; description: "How much of the wallpaper shows through"; Slider { value: 40; onMoved: v => value = v } }
            }
        }

        Sample {
            label: "LIST · CLICKABLE, SELECTED, LEADS SOMEWHERE"
            Column {
                width: Tokens.px(460)
                Entry { glyph: "󰋋"; label: "HEADPHONES"; description: "Connected · 80%"; clickable: true; selected: true; leads: true; sign: Theme.sign.network }
                Entry { glyph: "󰓃"; label: "SPEAKERS"; description: "Built-in audio"; clickable: true; leads: true }
            }
        }

        legacy: [
            Sample {
                label: "SETTINGROW"
                Column {
                    width: Tokens.px(460)
                    SettingRow { label: "NIGHT LIGHT"; description: "Warmer colours after sunset"; Toggle { on: true } }
                }
            }
        ]
    }

    Specimen {
        title: "SECTION · COLLAPSIBLE"
        note: "NEW"
        mode: page.mode

        Sample {
            label: "CLICK A HEADER TO FOLD IT"
            Column {
                width: Tokens.px(460)
                spacing: Tokens.s3

                Section {
                    title: "OUTPUT"
                    glyph: "󰓃"
                    sign: Theme.sign.audio
                    headerRight: Chip { text: "2 DEVICES" }
                    Entry { label: "SPEAKERS"; description: "Built-in audio"; clickable: true; selected: true; sign: Theme.sign.audio }
                    Entry { label: "HEADPHONES"; description: "Bluetooth"; clickable: true }
                }

                Section {
                    title: "INPUT"
                    glyph: "󰍬"
                    sign: Theme.sign.audio
                    expanded: false
                    Entry { label: "MICROPHONE"; description: "Built-in"; clickable: true }
                }
            }
        }
    }
}
