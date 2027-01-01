// Agents window: tasks for coding agents, their projects, worktrees and accounts, shaped like Settings
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.components
import qs.modules.settings
import qs.services
import qs.theme

Scope {
    IpcHandler {
        target: "agents"
        function toggle(): void { Agents.toggle(); }
        function show(page: string): void { Agents.show(page); }
    }
    GlobalShortcut {
        appid: "overdrive"
        name: "agents"
        description: "Open or close the agents window"
        onPressed: Agents.toggle()
    }

    // merging a task into the shell's own files reloads it, which must not look like a crash
    PersistentProperties {
        id: kept
        reloadableId: "overdriveAgents"
        property bool open: false
        property string page: ""
        onReloaded: if (open) {
            Agents.page = page;
            Agents.open = true;
            Agents.load();
        }
    }
    Connections {
        target: Agents
        function onOpenChanged() { kept.open = Agents.open; kept.page = Agents.page; }
        function onPageChanged() { kept.page = Agents.page; }
    }

    LazyLoader {
        active: Agents.open

        FloatingWindow {
            title: "Overdrive Agents"
            visible: true
            implicitWidth: 1240
            implicitHeight: 800
            minimumSize: Qt.size(900, 560)
            color: Theme.bg
            onClosed: Agents.open = false

            Shortcut {
                sequence: "Escape"
                onActivated: body.back()
            }

            Glitch {
                id: tear
                anchors.fill: parent
                Component.onCompleted: Qt.callLater(() => tear.shown = true)

                SettingsBody {
                    id: body
                    anchors.fill: parent
                    shown: tear.shown
                    groups: Agents.groups
                    folds: Agents.folds
                    onFolded: (key, shut) => Agents.setFold(key, shut)
                    current: Agents.index
                    heading: "// AGENTS"
                    tag: "AGT-01"
                    searchable: Agents.pages.map(p => ({ name: p.name, words: p.words || "", group: "PAGE", sub: "", run: () => Agents.page = p.id }))
                    foot: Column {
                        id: plans
                        // the 5 hours of each account, and its week once that is nearly used up
                        readonly property var bars: Agents.accounts.reduce((all, a) => {
                            const own = Agents.limits(a).windows;
                            return [...all, ...own.filter(w => w.short === "5H").map(w => ({ label: a.toUpperCase(), how: w })),
                                ...own.filter(w => w.short === "WEEK" && w.high).map(w => ({ label: own.length > 1 ? "· WEEK" : a.toUpperCase() + " WEEK", how: w }))];
                        }, [])
                        visible: bars.length > 0
                        spacing: Tokens.s3
                        // crossing hairlines, as over a project
                        Item {
                            width: parent.width
                            height: Tokens.s4
                            Rectangle { width: parent.width; height: 1; color: Qt.alpha(Theme.muted, 0.35) }
                            Rectangle { x: Tokens.s3; y: -Tokens.s2; width: 1; height: 2 * Tokens.s2 + 1; color: Theme.muted }
                            Rectangle { width: 2 * Tokens.s3 + 1; height: 1; color: Theme.muted }
                        }
                        Txt { role: "label"; text: "LIMITS, 5 HOURS" }
                        Repeater {
                            model: plans.bars
                            LimitBar {
                                required property var modelData
                                label: modelData.label
                                how: modelData.how
                                resets: false
                            }
                        }
                    }
                    onPicked: i => Agents.page = Agents.pages[i].id
                    onCloseRequested: Agents.open = false
                }
            }
        }
    }
}
