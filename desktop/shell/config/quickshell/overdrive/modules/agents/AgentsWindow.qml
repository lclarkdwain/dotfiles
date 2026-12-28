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
                    current: Agents.index
                    heading: "// AGENTS"
                    tag: "AGT-01"
                    searchable: Agents.pages.map(p => ({ name: p.name, words: p.words || "", group: "PAGE", sub: "", run: () => Agents.page = p.id }))
                    onPicked: i => Agents.page = Agents.pages[i].id
                    onCloseRequested: Agents.open = false
                }
            }
        }
    }
}
