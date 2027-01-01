// One project: its tasks, its worktrees sorted by what removing them would lose (ADR 0026), and its settings
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string path: Agents.page.replace(/^project:/, "")
    readonly property var project: Agents.projects.find(p => p.path === path) ?? { path: path, name: "", account: "", disposable: [] }
    readonly property var answer: Agents.reports[path] ?? null
    readonly property var report: answer?.report ?? null
    readonly property var trees: report?.trees ?? []
    readonly property bool scanning: Agents.scanning === path || Agents.wanted === path
    readonly property var removal: Agents.removal?.path === path ? Agents.removal : null
    readonly property bool removing: removal !== null && Agents.removing

    property int tab: 0
    readonly property var tasks: Tasks.list.filter(t => t.project === path)
    // finished tasks shown
    property int shownDone: 5
    readonly property bool looking: tab === 1
    onLookingChanged: if (looking && answer === null && !removing) Agents.scan(path)
    // paths ticked for removal; only safe ones can be
    property var ticked: []
    readonly property var picked: trees.filter(t => t.group === "safe" && ticked.includes(t.path))
    property bool confirming: false
    // groups folded or unfolded by hand; the safe ones and long ones start folded
    property var flipped: []
    property string expanded: ""
    // build folders ticked to be called disposable
    property var names: []
    // called disposable until now: they stay in sight, to be ticked again
    property var unticked: []
    readonly property var folders: project.disposable.concat(unticked.filter(n => !project.disposable.includes(n))).sort()

    loading: scanning || Agents.changing
    toast: Agents.said || answer?.error || ""
    toastBad: Agents.said ? Agents.saidBad : true
    inForm: Agents.asked !== null || confirming
    leaveText: "GO BACK"
    function leaveForm() {
        if (Agents.asked !== null)
            Agents.answer(false);
        else
            confirming = false;
    }

    Component.onDestruction: { Agents.said = ""; Agents.asked = null; }

    // what counts as safe depends on these names
    readonly property string disposable: project.disposable.join("\n")
    onDisposableChanged: {
        names = [];
        if (answer !== null)
            Agents.scan(path);
    }

    function flip(list, x) {
        return list.includes(x) ? list.filter(y => y !== x) : list.concat([x]);
    }
    function nameOf(path) {
        return path.split("/").pop();
    }

    AgentAsk {}

    Tabs {
        visible: !root.inForm
        keys: true
        numbered: false
        labels: ["TASKS", "WORKTREES", "SETTINGS"]
        current: root.tab
        onPicked: i => root.tab = i
    }

    // ---- work, then tasks
    SettingsSection {
        id: works
        readonly property var them: Chats.list.filter(c => c.report && c.project === root.path)
        readonly property var away: them.filter(c => c.away)
        property bool all: false
        visible: root.tab === 0 && !root.inForm
        title: "WORK"
        spacing: 0
        headerRight: Row {
            spacing: Tokens.s3
            Button { text: "AS A LEAD"; enabled: root.project.account !== ""; onClicked: Chats.work(root.path, "", true) }
            Button { text: "NEW WORK HERE"; primary: true; enabled: root.project.account !== ""; onClicked: Chats.work(root.path) }
        }
        Txt { visible: works.them.length === works.away.length; width: parent.width; wrapMode: Text.Wrap; text: "Nothing yet. Say what you want in a chat, and follow it here." }
        Repeater { model: Chats.tree(works.them.filter(c => !c.away || works.all)); ChatRow { required property var modelData; chat: modelData.chat; depth: modelData.depth } }
        Button { visible: works.away.length > 0 && !works.all; text: works.away.length + " PUT AWAY"; onClicked: works.all = true }
    }
    SettingsSection {
        id: chats
        readonly property var them: Chats.list.filter(c => !c.report && c.project === root.path)
        property bool all: false
        readonly property var away: them.filter(c => c.away)
        visible: root.tab === 0 && !root.inForm
        title: "CHATS"
        spacing: 0
        headerRight: Row {
            spacing: Tokens.s3
            Button { text: "ASK ONLY"; onClicked: Chats.start(root.path, false) }
            Button { text: "CLAUDE AS USUAL"; onClicked: Chats.start(root.path, true) }
        }
        Txt { visible: chats.them.length === chats.away.length; width: parent.width; wrapMode: Text.Wrap; text: "Ask about this project, or think something through. ASK ONLY changes nothing. CLAUDE AS USUAL can change its files." }
        Repeater { model: chats.them.filter(c => !c.away || chats.all); ChatRow { required property var modelData; chat: modelData } }
        Button { visible: chats.away.length > 0 && !chats.all; text: chats.away.length + " PUT AWAY"; onClicked: chats.all = true }
    }
    SettingsSection {
        id: doneTasks
        readonly property var them: root.tasks.filter(t => t.closed)
        visible: root.tab === 0 && !root.inForm && them.length > 0
        title: "FINISHED"
        spacing: 0
        headerRight: Txt { role: "caption"; text: String(doneTasks.them.length) }
        Repeater { model: doneTasks.them.slice(0, root.shownDone); TaskRow {} }
        Button { visible: doneTasks.them.length > root.shownDone; text: (doneTasks.them.length - root.shownDone) + " OLDER"; onClicked: root.shownDone = 1000 }
    }

    // ---- removing: the question, the progress, the outcome
    SettingsSection {
        visible: root.confirming
        sign: Theme.head
        title: "REMOVE " + root.picked.length + (root.picked.length === 1 ? " WORKTREE?" : " WORKTREES?")
        headerRight: Row {
            spacing: Tokens.s4
            Button { text: "GO BACK"; primary: true; onClicked: root.confirming = false }
            Button {
                text: "REMOVE " + root.picked.length
                danger: true
                enabled: root.picked.length > 0 && !Agents.removing
                onClicked: {
                    Agents.remove(root.path, root.picked.map(t => t.path));
                    root.confirming = false;
                    root.ticked = [];
                }
            }
        }

        Repeater {
            model: ["Every one is merged, with nothing uncommitted", "Their branches are kept. Only the folders go", "Each is checked again right before its turn, and stays if anything changed",
                ...(root.project.disposable.length ? ["Build folders go with them: " + root.project.disposable.join(", ")] : [])]
            Txt {
                required property string modelData
                width: parent.width
                wrapMode: Text.Wrap
                text: "·  " + modelData
            }
        }
        Item { width: 1; height: Tokens.s3 }
        Repeater {
            model: root.confirming ? root.picked : []
            Row {
                required property var modelData
                spacing: Tokens.s5
                Txt { width: Tokens.px(300); font.bold: true; text: Redact.mask(root.nameOf(modelData.path)) }
                Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Redact.mask(modelData.branch) }
            }
        }
    }

    SettingsSection {
        visible: root.removal !== null && root.tab === 1 && !root.inForm
        title: root.removing ? "REMOVING" : "LAST REMOVAL"
        headerRight: Button {
            text: root.removing ? "STOP AFTER THIS ONE" : "CLOSE"
            onClicked: root.removing ? Agents.stopRemoving() : Agents.removal = null
        }
        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            color: root.removal?.error ? Theme.alert : Theme.bright
            text: root.removal?.error || (root.removal?.done ?? 0) + " of " + (root.removal?.total ?? 0) + " removed" + (root.removing ? ". You can close this window, it goes on" : ". Their branches are still there")
        }
        Repeater {
            model: Object.keys(root.removal?.kept ?? {})
            Txt {
                required property string modelData
                width: parent.width
                wrapMode: Text.Wrap
                text: "·  " + Redact.mask(root.nameOf(modelData)) + " stays: " + (root.removal?.kept[modelData] ?? "")
            }
        }
    }

    // ---- build folders, asked once
    SettingsSection {
        id: buildFolders
        readonly property var suggested: (root.report?.suggested ?? []).slice(0, 12)
        readonly property int held: root.trees.filter(t => (t.ignored || []).length > 0).length
        visible: suggested.length > 0 && root.tab === 1 && !root.inForm
        title: "CAN THESE ALWAYS BE MADE AGAIN?"
        headerRight: Button {
            text: root.names.length ? "YES, THESE " + root.names.length : "TICK SOME"
            primary: root.names.length > 0
            enabled: root.names.length > 0 && !Agents.changing
            onClicked: Agents.change(["worktree", "disposable", root.path, ...root.project.disposable, ...root.names], "", false)
        }

        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            text: "Git ignores these, so it would delete them without a word. They keep " + buildFolders.held + (buildFolders.held === 1 ? " worktree" : " worktrees") + " from being safe. Tick only what a build or an install brings back."
        }
        Flow {
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: root.report?.suggested?.slice(0, 12) ?? []
                Tick {
                    required property string modelData
                    text: modelData
                    on: root.names.includes(modelData)
                    onClicked: root.names = root.flip(root.names, modelData)
                }
            }
        }
    }

    // ---- the list
    SettingsSection {
        visible: root.tab === 1 && !root.inForm
        title: "WORKTREES"
        spacing: 0
        headerRight: Row {
            spacing: Tokens.s5
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.scanning ? "READING…" : root.report ? String(root.trees.length) : "" }
            Button { text: "REFRESH"; busy: root.scanning; enabled: !root.removing; onClicked: Agents.scan(root.path) }
        }

        Field { id: find; visible: root.trees.length > 5; width: parent.width; secret: true; hint: "FIND A WORKTREE OR BRANCH" }
        Txt { visible: root.report === null && root.scanning; topPadding: Tokens.s4; text: "Looking at every worktree. A big project takes a few seconds." }
        Txt { visible: root.report !== null && root.trees.length === 0; topPadding: Tokens.s4; text: "There are no worktrees, only the main folder." }
        Repeater {
            model: root.report?.notes ?? []
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; topPadding: Tokens.s4; color: Theme.warn; text: Redact.mask(modelData) }
        }

        Repeater {
            model: [
                { id: "unsaved", name: "UNSAVED WORK", tone: Theme.warn },
                { id: "in-progress", name: "IN PROGRESS", tone: Theme.accent },
                { id: "unknown", name: "CAN'T TELL", tone: Theme.fg },
                { id: "safe", name: "SAFE TO REMOVE", tone: Theme.accent }
            ]

            Column {
                id: group
                required property var modelData
                readonly property bool safe: modelData.id === "safe"
                readonly property string query: find.text.trim().toLowerCase()
                readonly property var rows: root.trees.filter(t => t.group === modelData.id && (t.path + " " + t.branch).toLowerCase().includes(query))
                readonly property bool shown: query !== "" || root.flipped.includes(modelData.id) === (safe || rows.length > 10)

                visible: rows.length > 0
                width: parent ? parent.width : 0

                Item {
                    width: parent.width
                    height: Tokens.px(40)
                    ListRow {
                        width: Tokens.px(300)
                        height: parent.height
                        navigable: true
                        onClicked: root.flipped = root.flip(root.flipped, group.modelData.id)
                        Txt {
                            anchors.verticalCenter: parent.verticalCenter
                            role: "label"
                            color: group.modelData.tone
                            text: (group.shown ? "⌄ " : "› ") + group.modelData.name + "  " + group.rows.length
                        }
                    }
                    Row {
                        visible: group.safe
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Tokens.s4
                        Button {
                            readonly property bool all: root.picked.length > 0
                            text: all ? "SELECT NONE" : "SELECT " + group.rows.length
                            enabled: !root.removing
                            onClicked: root.ticked = all ? [] : group.rows.map(t => t.path)
                        }
                        Button {
                            text: root.picked.length ? "REMOVE " + root.picked.length + "…" : "REMOVE…"
                            enabled: root.picked.length > 0 && !root.scanning && !Agents.removing
                            onClicked: { root.contentY = -root.topMargin; root.confirming = true; }
                        }
                    }
                }

                Repeater {
                    model: group.shown ? group.rows : []

                    ListRow {
                        id: row
                        required property var modelData
                        readonly property bool open: root.expanded === modelData.path
                        width: group.width
                        height: Tokens.px(34) + (open ? more.implicitHeight + Tokens.s4 : 0)
                        navigable: true
                        // a safe one is ticked; any other opens to all of its reasons
                        onClicked: {
                            if (!group.safe)
                                root.expanded = open ? "" : modelData.path;
                            else if (!root.removing)
                                root.ticked = root.flip(root.ticked, modelData.path);
                        }

                        Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, row.open ? 0.08 : row.hovered ? 0.05 : 0) }
                        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.6) }

                        Item {
                            width: parent.width
                            height: Tokens.px(34)
                            Box { visible: group.safe; on: root.ticked.includes(row.modelData.path); anchors.verticalCenter: parent.verticalCenter }
                            Txt { visible: !group.safe; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: row.open ? "⌄" : "›" }
                            Txt {
                                x: Tokens.px(24)
                                width: parent.width * 0.32
                                anchors.verticalCenter: parent.verticalCenter
                                font.bold: true
                                text: Redact.mask(root.nameOf(row.modelData.path))
                            }
                            Txt {
                                anchors.left: parent.left
                                anchors.leftMargin: Tokens.px(24) + parent.width * 0.34
                                anchors.right: age.left
                                anchors.rightMargin: Tokens.s5
                                anchors.verticalCenter: parent.verticalCenter
                                color: Theme.muted
                                text: row.modelData.reasons[0] ?? ""
                            }
                            Txt { id: age; anchors.right: parent.right; anchors.rightMargin: Tokens.s4; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Agents.ago(row.modelData.used) }
                        }

                        Column {
                            id: more
                            visible: row.open
                            x: Tokens.px(24)
                            y: Tokens.px(34)
                            width: parent.width - 2 * x
                            spacing: Tokens.s3
                            Repeater {
                                model: row.open ? row.modelData.reasons.slice(1) : []
                                Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "·  " + modelData }
                            }
                            Txt { width: parent.width; elide: Text.ElideMiddle; role: "caption"; text: Redact.mask(row.modelData.path) }
                            Txt { width: parent.width; role: "caption"; text: "BRANCH  " + (Redact.mask(row.modelData.branch) || "NONE") }
                            Row {
                                spacing: Tokens.s3
                                Button { text: "TERMINAL"; onClicked: Agents.outside(() => Projects.terminal(Agents.project(row.modelData.path))) }
                                Button { text: "EDITOR"; onClicked: Agents.outside(() => Projects.edit(Agents.project(row.modelData.path))) }
                                Button {
                                    readonly property var task: Tasks.open.find(t => t.worktree === row.modelData.path) ?? null
                                    visible: row.modelData.branch !== ""
                                    text: task ? "OPEN ITS WORK" : "CONTINUE AS WORK"
                                    onClicked: {
                                        if (task)
                                            Agents.page = "chat:" + task.chat;
                                        else
                                            Chats.work(root.path, Agents.project(row.modelData.path).path);
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // ---- settings
    SettingsSection {
        visible: root.tab === 2 && !root.inForm
        title: "SETTINGS"

        SettingRow {
            label: "FOLDER"
            description: Redact.mask(root.path)
            Row {
                spacing: Tokens.s3
                Button { text: "TERMINAL"; onClicked: Agents.outside(() => Projects.terminal(Agents.project(root.path))) }
                Button { text: "EDITOR"; onClicked: Agents.outside(() => Projects.edit(Agents.project(root.path))) }
            }
        }
        SettingRow {
            label: "ACCOUNT"
            description: "New Claude sessions in this project use it. Open ones and old chats stay where they are."
            Row {
                spacing: Tokens.s3
                Repeater {
                    model: Agents.accounts
                    Button {
                        required property string modelData
                        text: modelData.toUpperCase()
                        primary: root.project.account === modelData
                        enabled: !Agents.changing
                        onClicked: if (!primary)
                            Agents.change(["project", "add", root.path, "--account", modelData], "", false)
                    }
                }
            }
        }
        SettingRow {
            label: "MERGE WITHOUT A PULL REQUEST"
            description: root.project.merge ? "A finished task can go straight into the main branch. It still asks you first." : "Off: a finished task can only become a pull request."
            Toggle { on: root.project.merge === true; onToggled: if (!Agents.changing) Agents.change(["project", "merge", root.path, on ? "off" : "on"], "", false) }
        }
        SettingRow {
            visible: root.project.merge === true && root.project.mergeAs !== ""
            label: "WHAT THE MAIN BRANCH GETS"
            description: (Agents.mergeWays.find(w => w.id === root.project.mergeAs)?.text ?? "") + ". You can pick another way at each merge."
            Row {
                spacing: Tokens.s3
                Repeater {
                    model: Agents.mergeWays
                    Button {
                        required property var modelData
                        text: modelData.name
                        primary: root.project.mergeAs === modelData.id
                        enabled: !Agents.changing
                        onClicked: if (!primary) Agents.change(["project", "merge", root.path, modelData.id], "", false)
                    }
                }
            }
        }
        SettingRow {
            label: "WORK ON REVIEWS BY ITSELF"
            description: root.project.quiet ? "Off: when a review comes or a check fails, the agent waits until you say so." : "When a review comes or a check fails, the agent starts on it here. Nothing is sent without you."
            Toggle { on: root.project.quiet !== true; onToggled: if (!Agents.changing) Agents.change(["project", "reviews", root.path, on ? "off" : "on"], "", false) }
        }
        SettingRow {
            label: "BUILD FOLDERS"
            description: root.folders.length ? "A worktree may lose the ticked ones. Press one to change that." : "None. A worktree with ignored files of its own never counts as safe."
        }
        Flow {
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: root.folders
                Tick {
                    required property string modelData
                    text: modelData
                    on: root.project.disposable.includes(modelData)
                    onClicked: {
                        const left = root.flip(root.project.disposable, modelData), kept = root.unticked.filter(n => n !== modelData).concat(on ? [modelData] : []);
                        Agents.change(["worktree", "disposable", root.path, ...(left.length ? left : ["--none"])], "", false);
                        root.unticked = kept; // last, as it makes this row anew
                    }
                }
            }
        }
        SettingRow {
            label: "REMOVE FROM OVERDRIVE"
            description: "The folder, its code and its worktrees stay. Only these settings go."
            Button { text: "REMOVE"; danger: true; confirm: true; enabled: !Agents.changing && !root.removing; onClicked: Agents.change(["project", "remove", root.path], "accounts", false) }
        }
        Note { text: "SAVED ON THIS COMPUTER ONLY, NOT IN THE PROJECT" }
    }

    component ChatRow: ListRow {
        id: chatRow
        property var chat: ({})
        property int depth: 0
        readonly property real inset: Math.min(depth, 3) * Tokens.px(22)
        width: parent ? parent.width : 0
        height: Tokens.px(34)
        navigable: true
        onClicked: Agents.page = "chat:" + chat.id
        Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, chatRow.hovered ? 0.05 : 0) }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.6) }
        Txt { visible: chatRow.depth > 0; x: chatRow.inset - Tokens.px(16); anchors.verticalCenter: parent.verticalCenter; color: Theme.muted; text: "└" }
        Txt { x: chatRow.inset; width: parent.width * 0.5 - x; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideRight; font.bold: true; text: Redact.mask(chatRow.chat.title) }
        Txt { x: parent.width * 0.53; width: parent.width * 0.32; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: chatRow.chat.needs_you ? Theme.head : Theme.muted; text: [chatRow.chat.edits ? "CAN EDIT" : "", chatRow.chat.away ? "PUT AWAY" : Chats.doing(chatRow.chat) || Chats.wrote(chatRow.chat) || (chatRow.chat.open ? "OPEN" : "")].filter(s => s).join("  ·  ") }
        Txt { anchors.right: parent.right; anchors.rightMargin: Tokens.s4; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Agents.ago(chatRow.chat.used) }
    }
    component Box: Rectangle {
        property bool on: false
        width: Tokens.px(13)
        height: width
        color: on ? Theme.accent : "transparent"
        border.color: on ? Theme.accent : Theme.dim
    }
    component Tick: ListRow {
        id: tick
        property string text
        property bool on: false
        width: box.width + label.implicitWidth + Tokens.s3 + Tokens.s4
        height: Tokens.px(24)
        navigable: true
        Box { id: box; on: tick.on; anchors.verticalCenter: parent.verticalCenter }
        Txt { id: label; anchors.left: box.right; anchors.leftMargin: Tokens.s3; anchors.verticalCenter: parent.verticalCenter; role: "caption"; font.pixelSize: 12; color: tick.on ? Theme.bright : Theme.fg; text: tick.text }
    }
}
