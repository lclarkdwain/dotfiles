// Where every task of a lead and its agents stands, as `overdrive agent chat` worked it out. A row with an agent opens its
// page, any other one unfolds
import QtQuick
import qs.components
import qs.services
import qs.theme

Column {
    id: root
    property var rows: []
    // the lines of the list of this work, with all that they say
    property var lines: []
    property var goal: []
    // nothing can be started or taken off now
    property bool still: false
    // what the owner said they did, see task/claim.go
    property var claims: []
    signal did(int line)
    signal start(int line)
    signal check(int line)
    // of is the work whose list it is on, "" for this one
    signal aside(int line, string how, string of)
    signal back(int line, string of)
    signal agree(int line, int rev)

    // the groups that are folded and shown
    property var shown: []
    property string open: ""
    width: parent?.width ?? 0
    spacing: Tokens.s5
    topPadding: Tokens.s3

    // after a merge a line is not there any more, and its words are not needed
    function details(row: var): var {
        const left = row.list ? Chats.find(row.list)?.left : null;
        return row.own ? lines.find(l => l.id === row.own) ?? null : left ? [...left.lines ?? [], ...left.aside ?? []].find(l => l.id === row.nth) ?? null : null;
    }
    // the second line: who has it, how it stands, and what it waits for
    function says(row: var): string {
        const who = Chats.find(row.work ?? ""), pr = row.pull_request ? "#" + row.pull_request : "";
        const task = row.other ? Tasks.find(row.task) : null;
        const state = task ? Tasks.say(task) : row.group === "done" ? (row.state ?? "") : who ? who.away ? "put away" : Chats.say(who) : "";
        const marks = ({ "none": "nobody looked yet whether it fits beside the rest", "old": "looked at before something changed" });
        return [row.yes ? "goes beyond the goal, so it needs your yes" : "", row.who, state, state.includes(pr) ? "" : pr, row.at ? "now at " + row.at : "",
            row.person ? "waits for " + row.person : "", row.after?.length ? "after " + row.after.join(", ") : "", row.group === "can start now" ? marks[row.check] ?? "" : "", ["parked", "dropped"].includes(row.group) ? row.why : ""
        ].filter(s => s).join("  ·  ");
    }

    Repeater {
        model: ["needs you", "being built", "can start now", "waits", "parked", "done", "dropped"]
        Column {
            id: group
            required property string modelData
            readonly property var all: root.rows.filter(r => r.group === modelData)
            readonly property bool folds: ["done", "dropped"].includes(modelData)
            readonly property bool folded: folds && !root.shown.includes(modelData)
            readonly property bool aside: ["parked", "dropped"].includes(modelData)
            readonly property color tone: modelData === "needs you" ? Theme.head : modelData === "being built" ? Theme.accent : Theme.muted
            visible: all.length > 0
            width: root.width
            ListRow {
                width: parent.width
                height: Tokens.px(22)
                navigable: group.folds
                enabled: group.folds
                onClicked: root.shown = group.folded ? [...root.shown, group.modelData] : root.shown.filter(g => g !== group.modelData)
                Txt { id: head; role: "caption"; font.bold: true; color: group.tone; text: group.modelData.toUpperCase() }
                Rectangle { anchors.left: head.right; anchors.leftMargin: Tokens.s4; anchors.right: number.left; anchors.rightMargin: Tokens.s4; y: Tokens.px(8); height: 1; color: Qt.alpha(group.tone, 0.35) }
                Txt { id: number; anchors.right: parent.right; role: "caption"; color: group.tone; text: group.all.length + (group.folds ? group.folded ? "   SHOW" : "   FOLD" : "") }
            }
            Repeater {
                model: group.folded ? [] : group.all
                ListRow {
                    id: row
                    required property var modelData
                    readonly property var line: root.details(modelData)
                    readonly property var claim: {
                        const c = others || !line?.person ? undefined : root.claims.filter(c => c.kind === "line" && c.of === String(line.id)).pop();
                        return c?.text === line?.person ? c ?? null : null;
                    }
                    readonly property string key: (modelData.line ?? "") + modelData.title
                    readonly property bool unfolded: root.open === key
                    // on the list of another agent, whose page has the rest
                    readonly property bool others: !!modelData.list
                    readonly property int nth: modelData.own ?? modelData.nth ?? 0
                    width: group.width
                    height: words.height + 2 * Tokens.s3
                    navigable: true
                    onClicked: modelData.work && Chats.find(modelData.work) && !modelData.who?.startsWith("Lead") ? Agents.page = "chat:" + modelData.work : modelData.task ? Agents.page = "task:" + modelData.task : root.open = unfolded ? "" : key
                    Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, row.hovered ? 0.05 : 0) }
                    Txt { id: code; y: Tokens.s3 + Tokens.px(2); width: Tokens.px(38); elide: Text.ElideRight; role: "caption"; color: group.tone; text: row.modelData.line ?? "" }
                    Column {
                        id: words
                        x: code.width + Tokens.s3
                        y: Tokens.s3
                        width: parent.width - x - end.width - Tokens.s5
                        spacing: Tokens.s1
                        Txt { width: parent.width; elide: Text.ElideRight; wrapMode: row.unfolded ? Text.Wrap : Text.NoWrap; font.pixelSize: Tokens.row; color: group.folds ? Theme.muted : Theme.fg; text: Redact.mask(row.modelData.title) }
                        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; maximumLineCount: row.unfolded ? 20 : 2; elide: Text.ElideRight; role: "caption"; color: group.modelData === "needs you" ? group.tone : Theme.muted; text: Redact.mask(root.says(row.modelData)).toUpperCase() }
                        Loader {
                            active: row.unfolded && row.line !== null
                            visible: active
                            width: parent.width
                            sourceComponent: Column {
                                spacing: Tokens.s2
                                topPadding: Tokens.s2
                                Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(row.line?.why ?? "") }
                                Txt { visible: row.claim !== null; width: parent.width; wrapMode: Text.Wrap; color: row.claim?.found ? Theme.warn : Theme.accent; text: row.claim?.found ? "The agent looked. Still missing: " + Redact.mask(row.claim.say) : "You did it, and the agent checks" }
                                Txt { visible: !!row.line?.parts; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "May change: " + Redact.mask(row.line?.parts ?? "") }
                                Txt { visible: !!row.line?.apart; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "Fits beside the rest: " + Redact.mask(row.line?.apart ?? "") }
                                Txt { visible: !row.others && !!row.line?.goal?.length; role: "caption"; text: "FOR THE GOAL: " + (row.line?.goal ?? []).map(n => root.goal.findIndex(i => i.id === n) + 1).filter(n => n > 0).map(n => "POINT " + n).join(", ") }
                                Row {
                                    visible: !root.still
                                    spacing: Tokens.s5
                                    Word { visible: row.modelData.yes === true; text: "YES, BUILD IT"; onClicked: root.agree(row.modelData.own, row.line?.rev ?? 0) }
                                    Word { visible: !row.others && row.line?.check === "waits" && !row.modelData.yes; text: "CHECK AGAIN"; onClicked: root.check(row.modelData.own) }
                                    Word { visible: !row.others && !group.aside && !!row.line?.person && (row.claim === null || !!row.claim.found); text: "I DID IT"; onClicked: root.did(row.modelData.own) }
                                    Word { visible: !row.others && !group.aside && !!row.line?.person && row.line?.check !== "waits" && !row.modelData.yes; text: "START ANYWAY…"; onClicked: root.start(row.modelData.own) }
                                    Word { visible: !row.others && group.modelData === "parked" && row.line?.check !== "waits"; text: "START…"; onClicked: root.start(row.modelData.own) }
                                    Word { visible: !group.aside; text: "PARK…"; onClicked: root.aside(row.nth, "parked", row.modelData.list ?? "") }
                                    Word { visible: group.modelData !== "dropped"; text: "DROP…"; onClicked: root.aside(row.nth, "dropped", row.modelData.list ?? "") }
                                    Word { visible: row.others; text: "OPEN ITS AGENT"; onClicked: Agents.page = "chat:" + row.modelData.list }
                                    Word { visible: group.aside; text: "TAKE IT BACK"; onClicked: root.back(row.nth, row.modelData.list ?? "") }
                                }
                            }
                        }
                    }
                    Item {
                        id: end
                        readonly property bool starts: group.modelData === "can start now" && !!row.modelData.own && !root.still
                        anchors.right: parent.right
                        y: Tokens.s3
                        readonly property bool asks: row.modelData.yes === true && !!row.modelData.own && !root.still
                        width: starts ? go.width : asks ? read.width : when.width
                        height: Tokens.px(20)
                        Word { id: go; visible: end.starts; text: "START…"; onClicked: root.start(row.modelData.own) }
                        Word { id: read; visible: end.asks; text: row.unfolded ? "FOLD" : "READ IT"; onClicked: root.open = row.unfolded ? "" : row.key }
                        Txt { id: when; visible: !end.starts && !end.asks; y: Tokens.px(2); role: "caption"; text: row.modelData.since ? Agents.ago(row.modelData.since) : "" }
                    }
                }
            }
        }
    }

    component Word: ListRow {
        id: word
        property alias text: said.text
        width: said.implicitWidth
        height: Tokens.px(20)
        navigable: true
        Txt { id: said; anchors.verticalCenter: parent.verticalCenter; role: "caption"; font.bold: true; color: word.hovered ? Theme.bright : Theme.accent }
    }
}
