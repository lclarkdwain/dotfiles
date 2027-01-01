// All work by who has to act, how many agents work at once, and what is left of the plans (ADR 0027)
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var works: Chats.works
    readonly property var working: works.filter(c => !c.needs_you && ["working", "in review", "starting", "news from github", "can't tell"].includes(c.state))
    readonly property var waiting: works.filter(c => ["pull request", "in merge queue", "waits its turn", "waits for the plan", "waits for its helpers", "waits for somebody else", "waits for its agents", "waits for the lead", "the lead looks first", "has its answer", "checks what you did", "being corrected", "the lead looks at it", "goes on soon", "waits for more news"].includes(c.state))
    readonly property var needing: Chats.needing
    // what a work's agent asked in words, which an answer from here settles
    readonly property var questions: needing.filter(c => root.answerable(c))
    property string picked: ""
    readonly property var asking: questions.find(c => c.id === picked) ?? questions[0] ?? null
    readonly property string askingId: asking?.id ?? ""
    onAskingIdChanged: said.text = ""
    function answerable(c: var): bool {
        return !!c.report && !c.away && c.state === "question" && !!c.report.asks && !c.asks;
    }
    function answer(c: var): void {
        picked = c.id;
        contentY = -topMargin;
        said.focusInput();
    }
    readonly property var resting: works.filter(c => c.state === "your turn" || c.state === "merged" && !c.needs_you && Chats.restParked(c))
    // merged ones with nothing left to do, and what was put away today
    readonly property var done: Chats.list.filter(c => c.report && (c.away ? new Date(c.used).toDateString() === new Date().toDateString() : c.state === "merged" && !c.needs_you && !Chats.restParked(c)))
    // the works that belong together stand together, where the most urgent of them belongs
    readonly property var shown: {
        const lists = [needing, working, waiting, resting, done], all = [...new Set([].concat(...lists))], families = [];
        for (const row of Chats.tree(all)) {
            if (row.depth === 0)
                families.push({ rows: [], at: all.length });
            const f = families[families.length - 1];
            f.rows.push(row);
            f.at = Math.min(f.at, all.indexOf(row.chat));
        }
        families.sort((a, b) => a.at - b.at);
        return lists.map((_, i) => [].concat(...families.filter(f => lists.findIndex(l => l.includes(all[f.at])) === i).map(f => f.rows)));
    }
    readonly property int atOnce: Agents.config?.together || 2

    toast: Agents.said || Tasks.ended["chat:next"]?.bad && Tasks.ended["chat:next"].text || Chats.notClosed || Agents.error || Chats.error
    toastBad: Agents.said ? Agents.saidBad : true
    Component.onCompleted: { Agents.load(); Chats.load(); }
    Component.onDestruction: { Agents.said = ""; Chats.closing = ""; }

    SettingsSection {
        visible: Chats.known && root.works.length === 0 && root.needing.length === 0 && root.done.length === 0
        title: "NO WORK YET"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Start one, and say in its chat what you want. You see here how it goes." }
        Button { text: "NEW WORK"; primary: true; onClicked: Agents.page = "newwork" }
    }
    // ---- what the agents ask, one after the other, answered here (ADR 0029). A question that Claude Code shows with
    // choices is answered in its chat
    SettingsSection {
        id: inbox
        readonly property string key: root.asking ? "chat:" + root.asking.id : ""
        readonly property bool sending: key !== "" && !!Tasks.busy[key]
        readonly property var failed: key !== "" && Tasks.ended[key]?.bad ? Tasks.ended[key] : null
        function send() {
            if (said.text.trim() !== "" && !sending)
                Tasks.run(key, "Sending your answer", ["reply", root.asking.id, "--", said.text.trim()], "work");
        }
        visible: root.asking !== null
        sign: Theme.head
        title: root.questions.length > 1 ? "ASKS YOU  ·  " + (root.questions.indexOf(root.asking) + 1) + " OF " + root.questions.length : "ASKS YOU"
        Txt { width: parent.width; elide: Text.ElideRight; role: "caption"; text: Redact.mask((root.asking?.title ?? "").toUpperCase()) }
        Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; color: Theme.bright; text: Redact.mask(Tasks.plain(root.asking?.report?.asks ?? "")) }
        Field { id: said; width: parent.width; secret: true; hint: "Your answer"; onAccepted: inbox.send() }
        Txt { visible: inbox.failed !== null; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: Redact.mask(inbox.failed?.text ?? "") }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: inbox.sending ? "SENDING…" : "SEND"; primary: true; enabled: !inbox.sending && said.text.trim() !== ""; onClicked: inbox.send() }
            Button { text: "ITS PAGE"; onClicked: Agents.page = "chat:" + root.asking.id }
            Button { visible: root.questions.length > 1; text: "NEXT"; onClicked: root.picked = root.questions[(root.questions.indexOf(root.asking) + 1) % root.questions.length].id }
        }
    }
    Group { title: "NEEDS YOU"; sign: Theme.head; them: root.shown[0] }
    Group { title: "WORKING"; them: root.shown[1] }
    SettingsSection {
        id: queue
        readonly property int busy: Chats.places.length
        visible: Chats.queue.length > 0
        sign: Theme.muted
        title: "THE QUEUE"
        spacing: Tokens.s2
        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.muted
            text: (queue.busy === 1 ? "1 agent is" : queue.busy + " agents are") + " at work" + (queue.busy ? ": " + Redact.mask(Chats.places.map(c => c.title).join(", ")) : "") + ". At most " + root.atOnce + " may at the same time, which you can change below. These start by themselves, in this order."
        }
        Repeater {
            model: Chats.queue
            Item {
                id: next
                required property var modelData
                readonly property int most: Chats.parentOf(modelData)?.report?.most ?? 0
                width: parent.width
                height: Math.max(who.height, first.height)
                Txt { id: nth; anchors.verticalCenter: parent.verticalCenter; width: Tokens.px(28); font.pixelSize: Tokens.row; font.bold: true; color: next.modelData.place === 1 ? Theme.accent : Theme.muted; text: next.modelData.place }
                Column {
                    id: who
                    anchors.left: nth.right
                    anchors.right: first.left
                    anchors.rightMargin: Tokens.s4
                    anchors.verticalCenter: parent.verticalCenter
                    Txt { width: parent.width; elide: Text.ElideRight; font.pixelSize: Tokens.row; text: Redact.mask(next.modelData.title) }
                    Txt { width: parent.width; elide: Text.ElideRight; role: "caption"; text: [(next.modelData.name ?? "").toUpperCase(), next.modelData.place === 1 ? "NEXT" : "", next.modelData.state === "waits its turn" ? "" : Chats.say(next.modelData), next.most ? "ITS LEAD MAY HAVE " + next.most + " AT WORK" : ""].filter(s => s).join("  ·  ") }
                }
                Button {
                    id: first
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: "START IT NOW"
                    enabled: !Tasks.busy["chat:next"]
                    onClicked: Tasks.run("chat:next", "Starting", ["go", next.modelData.id, "--anyway"], "work")
                }
            }
        }
    }
    Group { title: "WAITING"; sign: Theme.muted; them: root.shown[2] }
    Group { title: "YOUR TURN, WHEN YOU LIKE"; sign: Theme.muted; them: root.shown[3] }
    Group { title: "DONE"; sign: Theme.muted; them: root.shown[4] }

    Row {
        visible: root.works.some(c => c.report.goal?.length)
        topPadding: Tokens.s5
        x: Tokens.s5
        spacing: Tokens.s6
        Repeater {
            model: [{ tone: Theme.accent, fill: true, text: "SHOWN" }, { tone: Theme.warn, text: "THE AGENT SAYS SO, OR YOU CHECK IT" }, { tone: Theme.alert, text: "FAILED" }, { tone: Theme.dim, text: "OPEN" }]
            Row {
                required property var modelData
                spacing: Tokens.s3
                Square { how: parent.modelData; anchors.verticalCenter: parent.verticalCenter }
                Txt { role: "caption"; text: parent.modelData.text }
            }
        }
    }

    SettingsSection {
        title: "LIMITS"
        SettingRow {
            label: "AGENTS AT WORK AT THE SAME TIME"
            description: "More of them wait, and start by themselves. Chats you write in yourself are never held back"
            Row {
                spacing: Tokens.s2
                Repeater {
                    model: 5
                    Button {
                        required property int index
                        text: String(index + 1)
                        primary: root.atOnce === index + 1
                        enabled: !Agents.changing
                        onClicked: if (root.atOnce !== index + 1) Agents.change(["work", "together", String(index + 1)], "", false)
                    }
                }
            }
        }
        SettingRow {
            id: use
            readonly property var now: AgentUsage.now
            readonly property int part: now?.limit ? Math.round(100 * now.memory / now.limit) : 0
            visible: now !== null
            label: "MEMORY OF ALL AGENTS"
            description: !now?.agents.length ? "No agent runs now" : AgentUsage.gb(now.memory) + (now.limit ? " of " + AgentUsage.gb(now.limit) + ". When it is full, one of their programs is ended, and your apps stay" : ". No limit is set. Run overdrive update") + "\nCPU: " + now.cpu + "% of the computer"
            Row {
                visible: !!use.now?.limit
                spacing: Tokens.s4
                Meter { width: Tokens.px(180); height: Tokens.px(8); anchors.verticalCenter: parent.verticalCenter; count: 20; stretch: true; value: use.part; hot: use.part >= 85 }
                Txt { width: Tokens.px(34); horizontalAlignment: Text.AlignRight; role: "caption"; color: use.part >= 85 ? Theme.warn : Theme.fg; text: use.part + "%" }
            }
        }
        Repeater {
            model: Agents.accounts.filter(a => Agents.limits(a).text !== "")
            SettingRow {
                id: plan
                required property string modelData
                readonly property var how: Agents.limits(modelData)
                label: modelData.toUpperCase() + " PLAN"
                description: how.windows.length === 0 ? "Shows after the first chat" : (how.high ? "ALMOST USED UP   ·   " : "") + how.seen
                Column {
                    spacing: Tokens.s3
                    Repeater {
                        model: plan.how.windows
                        LimitBar { required property var modelData; how: modelData; label: modelData.name; barWidth: Tokens.px(180) }
                    }
                }
            }
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "THE LINE ON A BAR IS HOW MUCH OF ITS TIME HAS PASSED. NUMBERS COME FROM OPEN CHATS, OLD ONES ARE DIM" }
    }

    // an action that is only a word
    component Go: ListRow {
        id: go
        property alias text: word.text
        property color tone: Theme.accent
        width: word.implicitWidth
        height: Tokens.px(20)
        navigable: true
        Txt { id: word; anchors.verticalCenter: parent.verticalCenter; role: "caption"; font.bold: true; color: go.hovered ? Theme.bright : go.tone }
    }
    component Square: Rectangle {
        property var how: ({})
        width: Tokens.px(9)
        height: width
        color: how.fill ? how.tone : "transparent"
        border.color: how.tone ?? Theme.dim
    }
    component Group: SettingsSection {
        id: group
        property var them: []
        visible: them.length > 0
        spacing: 0
        Repeater {
            model: group.them
            WorkRow {
                required property var modelData
                chat: modelData.chat
                depth: modelData.depth
            }
        }
    }
    component WorkRow: ListRow {
        id: row
        property var chat: ({})
        property int depth: 0
        // what it is a part of, also when that is put away and not in the list
        readonly property var whole: Chats.parentOf(chat)
        readonly property real inset: Math.min(depth, 3) * Tokens.px(22)
        readonly property bool answers: !chat.away && !chat.open && ["question", "needs permission"].includes(chat.state)
        readonly property var goal: chat.report?.goal ?? []
        readonly property bool tight: width < Tokens.px(640)
        width: parent ? parent.width : 0
        height: Math.max(Tokens.px(46), line.height + 2 * Tokens.s4, names.height + 2 * Tokens.s3)
        navigable: true
        onClicked: Agents.page = "chat:" + chat.id
        Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, row.hovered ? 0.05 : 0) }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.6) }
        Loader {
            active: row.depth > 0
            sourceComponent: Item {
                Rectangle { x: row.inset - Tokens.px(14); y: -Tokens.s2; width: 1; height: row.height * 0.5 + 2 * Tokens.s2; color: Qt.alpha(Theme.muted, 0.6) }
                Rectangle { x: row.inset - Tokens.px(14) - Tokens.s1; y: row.height * 0.5; width: Tokens.px(13); height: 1; color: Theme.muted }
            }
        }
        Column {
            id: names
            x: row.inset
            width: parent.width * (row.tight ? 0.25 : 0.27) - x
            anchors.verticalCenter: parent.verticalCenter
            Txt { width: parent.width; elide: Text.ElideRight; font.pixelSize: Tokens.row; font.bold: true; color: row.chat.needs_you ? Theme.bright : Theme.fg; text: Redact.mask(row.chat.title) }
            Txt { visible: text !== ""; width: parent.width; elide: Text.ElideRight; text: Redact.mask(row.chat.report ? Chats.at(row.chat) : "") }
            Txt { width: parent.width; elide: Text.ElideRight; role: "caption"; text: row.depth > 0 ? (row.chat.name || "Separate agent").toUpperCase() : row.whole ? "PART OF " + Redact.mask(row.whole.title.toUpperCase()) : (row.chat?.report?.lead ? "LEADS · " : "") + Redact.mask((row.chat.report ? "" : "CHAT · ") + (row.chat.repo.split("/").pop() || row.chat.account).toUpperCase()) }
        }
        Column {
            id: line
            anchors.left: names.right
            anchors.leftMargin: Tokens.s5
            anchors.right: points.left
            anchors.rightMargin: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            Txt {
                width: parent.width
                wrapMode: Text.Wrap
                maximumLineCount: row.tight ? 3 : 2
                elide: Text.ElideRight
                color: row.chat.needs_you ? Theme.fg : Theme.muted
                text: Redact.mask(Chats.line(row.chat))
            }
            Row {
                visible: !row.chat.away && sign.text !== ""
                spacing: Tokens.s3
                Rectangle { anchors.verticalCenter: parent.verticalCenter; width: Tokens.px(6); height: width; radius: width / 2; color: row.chat.runs ? Theme.accent : "transparent"; border.color: row.chat.runs ? Theme.accent : Theme.muted }
                Txt { id: sign; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: [Chats.runs(row.chat), AgentUsage.of(row.chat.id)].filter(s => s).join(" · "); rightPadding: Tokens.s3 }
                Go { visible: Chats.closable(row.chat); anchors.verticalCenter: parent.verticalCenter; text: "CLOSE IT"; onClicked: Chats.close(row.chat) }
            }
        }
        Row {
            id: points
            anchors.right: age.left
            anchors.verticalCenter: parent.verticalCenter
            width: row.tight ? Math.min(implicitWidth, Tokens.px(84)) : Tokens.px(84)
            spacing: Tokens.px(3)
            Repeater {
                model: row.goal.slice(0, 7)
                Square { required property var modelData; how: Chats.square(modelData) }
            }
        }
        Txt { id: age; anchors.right: act.left; anchors.rightMargin: Tokens.s4; anchors.verticalCenter: parent.verticalCenter; width: Tokens.px(row.tight ? 54 : 66); horizontalAlignment: Text.AlignRight; role: "caption"; text: Agents.ago(row.chat.used) }
        Item {
            id: act
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: row.tight && !button.visible ? 0 : Tokens.px(84)
            height: button.height
            Button {
                id: button
                anchors.right: parent.right
                visible: row.chat.needs_you === true
                text: row.answers ? "ANSWER" : "LOOK"
                onClicked: root.answerable(row.chat) ? root.answer(row.chat) : row.answers ? Chats.resume(row.chat.id) : Agents.page = "chat:" + row.chat.id
            }
        }
    }
}
