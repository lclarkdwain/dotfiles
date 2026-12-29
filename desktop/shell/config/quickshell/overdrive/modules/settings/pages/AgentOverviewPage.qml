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
    readonly property var waiting: works.filter(c => ["pull request", "waits its turn", "waits for the plan", "waits for its helpers"].includes(c.state))
    readonly property var needing: Chats.needing
    readonly property var resting: works.filter(c => c.state === "your turn")
    // merged ones with nothing left to do, and what was put away today
    readonly property var done: Chats.list.filter(c => c.report && (c.away ? new Date(c.used).toDateString() === new Date().toDateString() : c.state === "merged" && !c.needs_you))
    readonly property int atOnce: Agents.config?.together || 2

    toast: Agents.said || Tasks.ended["chat:next"]?.bad && Tasks.ended["chat:next"].text || Agents.error || Chats.error
    toastBad: Agents.said ? Agents.saidBad : true
    Component.onCompleted: { Agents.load(); Chats.load(); }
    Component.onDestruction: Agents.said = ""

    SettingsSection {
        visible: Chats.known && root.works.length === 0 && root.needing.length === 0 && root.done.length === 0
        title: "NO WORK YET"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Start one, and say in its chat what you want. You see here how it goes." }
        Button { text: "NEW WORK"; primary: true; onClicked: Agents.page = "newwork" }
    }
    Group { title: "NEEDS YOU"; sign: Theme.head; them: root.needing }
    Group { title: "WORKING"; them: root.working }
    Group { title: "WAITING"; sign: Theme.muted; them: root.waiting }
    Group { title: "YOUR TURN, WHEN YOU LIKE"; sign: Theme.muted; them: root.resting }
    Group { title: "DONE"; sign: Theme.muted; them: root.done }
    SettingsSection {
        id: old
        readonly property var them: Tasks.open.filter(t => !t.work)
        visible: them.length > 0
        sign: Theme.muted
        title: "TASKS OF THE OLD KIND"
        spacing: 0
        Repeater { model: old.them; TaskRow {} }
    }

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
            WorkRow {}
        }
    }
    component WorkRow: ListRow {
        id: row
        required property var modelData
        readonly property bool answers: !modelData.away && !modelData.open && ["question", "needs permission"].includes(modelData.state)
        readonly property var goal: modelData.report?.goal ?? []
        readonly property bool tight: width < Tokens.px(640)
        width: parent ? parent.width : 0
        height: Math.max(Tokens.px(46), line.height + 2 * Tokens.s4, names.height + 2 * Tokens.s3)
        navigable: true
        onClicked: Agents.page = "chat:" + modelData.id
        Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, row.hovered ? 0.05 : 0) }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.6) }
        Column {
            id: names
            width: parent.width * (row.tight ? 0.25 : 0.27)
            anchors.verticalCenter: parent.verticalCenter
            Txt { width: parent.width; elide: Text.ElideRight; font.pixelSize: Tokens.row; font.bold: true; color: row.modelData.needs_you ? Theme.bright : Theme.fg; text: Redact.mask(row.modelData.title) }
            Txt { visible: text !== ""; width: parent.width; elide: Text.ElideRight; text: Redact.mask(row.modelData.report ? Chats.at(row.modelData) : "") }
            Txt { width: parent.width; elide: Text.ElideRight; role: "caption"; text: Redact.mask((row.modelData.report ? "" : "CHAT · ") + (row.modelData.repo.split("/").pop() || row.modelData.account).toUpperCase()) }
        }
        Txt {
            id: line
            anchors.left: names.right
            anchors.leftMargin: Tokens.s5
            anchors.right: points.left
            anchors.rightMargin: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            wrapMode: Text.Wrap
            maximumLineCount: row.tight ? 3 : 2
            elide: Text.ElideRight
            color: row.modelData.needs_you ? Theme.fg : Theme.muted
            text: Redact.mask(Chats.line(row.modelData))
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
        Txt { id: age; anchors.right: act.left; anchors.rightMargin: Tokens.s4; anchors.verticalCenter: parent.verticalCenter; width: Tokens.px(row.tight ? 54 : 66); horizontalAlignment: Text.AlignRight; role: "caption"; text: Agents.ago(row.modelData.used) }
        Item {
            id: act
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: row.tight && !button.visible ? 0 : Tokens.px(84)
            height: button.height
            Button {
                id: button
                anchors.right: parent.right
                visible: row.modelData.needs_you === true
                text: row.answers ? "ANSWER" : "LOOK"
                onClicked: row.answers ? Chats.resume(row.modelData.id) : Agents.page = "chat:" + row.modelData.id
            }
        }
    }
}
