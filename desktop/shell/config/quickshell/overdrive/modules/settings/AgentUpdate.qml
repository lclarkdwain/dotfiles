// What a work has for its open pull request, read and changed before it is sent (ADR 0027)
import QtQuick
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    property var task: null
    property string busy: ""
    // a command that proves the goal failed
    property bool unproven: false
    signal back
    signal talk
    signal send(var args)

    // as it was when it was opened: what is sent has to be what was read
    property var u: ({})
    readonly property bool moved: (task?.update?.id ?? "") !== u.id && busy === ""
    property var off: ({})
    property bool editing: false
    property var words: ({})
    function read(): void {
        u = task?.update ?? {};
        off = {};
        words = {};
        editing = false;
        title.text = u.title ?? "";
        body.text = u.text ?? "";
    }
    onVisibleChanged: if (visible) read()

    // whom to ask if the push clears their approval
    readonly property var again: off.push ? [] : u.again ?? []
    readonly property string onlyIf: again.join(" and ") + " to review again, if your new " + ((u.commits ?? []).length === 1 ? "commit clears" : "commits clear") + " the approval"
    // the question for a review is all there is, so a no has to be said
    readonly property bool onlyAsk: parts.length === 1 && parts[0] === "ask" && !(u.commits ?? []).length
    readonly property var parts: [["push", (u.commits ?? []).length > 0], ["description", !!u.title && !u.changed], ["replies", (u.replies ?? []).length > 0], ["ask", (u.ask ?? []).length > 0 || again.length > 0]].filter(p => p[1]).map(p => p[0])
    readonly property var ticked: parts.filter(p => !off[p])
    function flip(part: string): void {
        off = Object.assign({}, off, { [part]: !off[part] });
    }
    // lines of one text that the other does not have
    function news(a: string, b: string): int {
        const has = b.split("\n");
        return a.split("\n").filter(l => l.trim() && !has.includes(l)).length;
    }
    function many(n: int, one: string, more: string): string {
        return n + " " + (n === 1 ? one : more);
    }
    function go(anyway: bool): void {
        const args = ["--shown=" + u.id];
        for (const p of ["push", "description", "replies", "ask"])
            if (off[p])
                args.push("--skip=" + p);
        if (ticked.includes("description") && (title.text.trim() !== u.title.trim() || body.text.trim() !== (u.text ?? "").trim()))
            args.push("--title=" + title.text.trim(), "--body=" + body.text.trim());
        if (ticked.includes("replies"))
            for (const id in words)
                args.push("--reply=" + id + "=" + words[id].trim());
        if (anyway)
            args.push("--anyway");
        send(args);
    }

    width: parent.width

    SettingsSection {
        visible: root.moved
        sign: Theme.warn
        title: "SOMETHING CHANGED"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "This is not what would be sent any more. What you typed here is lost when you read it again." }
        Button { text: "READ IT AGAIN"; primary: true; onClicked: root.read() }
    }
    SettingsSection {
        title: "WHAT GOES TO GITHUB"
        spacing: Tokens.s5
        headerRight: Txt { role: "caption"; text: "UNTICK WHAT SHOULD WAIT" }

        Part {
            part: "push"
            head: "Push " + root.many((root.u.commits ?? []).length, "commit", "commits")
            note: root.u.unseen ? (root.u.unseen === root.u.commits?.length ? "NOT CHECKED BY A REVIEWER" : root.u.unseen + " NOT CHECKED BY A REVIEWER") : "CHECKED BY A REVIEWER"
            warns: root.u.unseen > 0
            action: "VIEW"
            onActed: Jobs.openApart("the changes", [...Config.agentTerminal, "git", "-C", root.task.repo, "-c", "core.pager=less -R", "diff", root.task.github.head, "refs/heads/" + root.task.branch])
            Repeater {
                model: root.u.commits ?? []
                Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(modelData.replace(/^\S+ /, "")) }
            }
        }
        Part {
            part: "description"
            head: "New description"
            note: root.many(root.news(root.u.text ?? "", root.u.old_text ?? ""), "NEW LINE", "NEW LINES") + ", " + root.news(root.u.old_text ?? "", root.u.text ?? "") + " GONE"
            action: root.editing ? "" : "EDIT"
            onActed: root.editing = true
            Txt { visible: !root.editing; width: parent.width; wrapMode: Text.Wrap; color: Theme.bright; text: Redact.mask(title.text) }
            Txt { visible: !root.editing; width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(Tasks.plain(body.text)) }
            Field { id: title; visible: root.editing; width: parent.width; secret: true }
            Area { id: body; visible: root.editing; width: parent.width; lines: 8; secret: true }
        }
        Part {
            part: "replies"
            head: root.many((root.u.replies ?? []).length, "reply", "replies")
            note: "EACH UNDER ITS COMMENT, OR TOGETHER IN A NEW ONE"
            Repeater {
                model: root.u.replies ?? []
                Column {
                    id: reply
                    required property var modelData
                    readonly property string words: root.words[modelData.id] ?? modelData.text
                    property bool editing: false
                    width: parent.width
                    spacing: Tokens.s1
                    Item {
                        width: parent.width
                        height: about.height
                        Txt { id: about; width: parent.width - edit.width - Tokens.s5; elide: Text.ElideRight; maximumLineCount: 1; color: Theme.muted; text: Redact.mask(reply.modelData.to + ": " + Tasks.plain(reply.modelData.about).split("\n")[0]) }
                        Go { id: edit; visible: !reply.editing; anchors.right: parent.right; text: "EDIT"; onClicked: reply.editing = true }
                    }
                    Txt { visible: !reply.editing; width: parent.width; wrapMode: Text.Wrap; color: Theme.bright; text: Redact.mask(reply.words) || "No reply" }
                    Area {
                        id: own
                        visible: reply.editing
                        width: parent.width
                        lines: 2
                        secret: true
                        hint: "Empty: it is never sent"
                        Component.onCompleted: text = reply.modelData.text
                        onTextChanged: if (reply.editing) root.words = Object.assign({}, root.words, { [reply.modelData.id]: text })
                    }
                }
            }
        }
        Part {
            part: "ask"
            head: "Ask " + Redact.mask((root.u.ask ?? []).length ? root.u.ask.join(" and ") + " to review again" : root.onlyIf)
            Txt { visible: (root.u.cleared ?? []).length > 0; width: parent.width; wrapMode: Text.Wrap; text: Redact.mask("The approval by " + (root.u.cleared ?? []).join(" and ") + " does not count any more") }
            Txt { visible: (root.u.ask ?? []).length > 0 && root.again.length > 0; width: parent.width; wrapMode: Text.Wrap; text: Redact.mask("Also " + root.onlyIf) }
        }
    }
    SettingsSection {
        id: checked
        readonly property var them: [
            { text: root.u.foreign ? "Somebody pushed to the branch. The agent has to take that in before anything can be pushed" : "Nobody else pushed to the branch", ok: !root.u.foreign },
            { text: root.u.changed ? "Somebody changed the description on GitHub. The agent writes the new one again" : "Nobody changed the description on GitHub", ok: !root.u.changed },
            ...((root.u.mentions ?? []).length ? [{ text: "It says that an AI made it: " + root.u.mentions.join(", "), ok: false }] : [{ text: "Nothing says that an AI made it", ok: true }])
        ]
        sign: them.every(c => c.ok) ? Theme.muted : Theme.warn
        title: "CHECKED"
        spacing: Tokens.s2
        headerRight: Txt { role: "caption"; text: root.task?.github ? "LAST LOOK: " + Agents.ago(root.task.github.read) : "" }
        Repeater {
            model: checked.them
            Item {
                required property var modelData
                width: parent.width
                height: what.height
                Txt { id: what; width: parent.width - ok.width - Tokens.s5; wrapMode: Text.Wrap; text: modelData.text }
                Txt { id: ok; anchors.right: parent.right; role: "caption"; color: modelData.ok ? Theme.accent : Theme.warn; text: modelData.ok ? "OK" : "LOOK" }
            }
        }
        Txt { visible: root.ticked.includes("push"); width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "The goal's commands and the project's own checks before a push run first. If one fails, nothing is sent" }
    }
    Column {
        width: parent.width
        topPadding: Tokens.s4
        spacing: Tokens.s4
        Txt { role: "caption"; text: root.busy ? root.busy.toUpperCase() + "…" : "SENT IN THIS ORDER. IF ONE FAILS, THE REST WAITS AND NOTHING IS SENT TWICE" }
        Flow {
            width: parent.width
            spacing: Tokens.s4
            Button { text: root.ticked.length === root.parts.length && root.parts.length > 1 ? "SEND ALL " + root.parts.length : "SEND"; primary: true; enabled: root.busy === "" && !root.moved && root.ticked.length > 0; onClicked: root.go(false) }
            Button { visible: root.unproven && root.ticked.includes("push"); text: "SEND ANYWAY"; confirm: true; enabled: root.busy === "" && !root.moved; onClicked: root.go(true) }
            Button { visible: root.onlyAsk; text: "DO NOT ASK"; enabled: root.busy === "" && !root.moved; onClicked: root.send(["--shown=" + root.u.id, "--skip=ask"]) }
            Button { text: "TELL THE AGENT SOMETHING FIRST"; onClicked: root.talk() }
            Button { text: "GO BACK"; onClicked: root.back() }
        }
    }

    // one thing that is sent, with a box to leave it out
    component Part: Item {
        id: one
        property string part: ""
        property string head: ""
        property string note: ""
        property bool warns: false
        property string action: ""
        default property alias content: inside.data
        readonly property bool on: root.off[part] !== true
        signal acted
        visible: root.parts.includes(part)
        width: parent.width
        height: top.height + (inside.height > 0 ? inside.height + Tokens.s2 : 0)
        ListRow {
            id: top
            width: parent.width - more.width - Tokens.s4
            height: Tokens.px(24)
            navigable: true
            onClicked: root.flip(one.part)
            Rectangle { y: (parent.height - height) / 2; width: Tokens.px(13); height: width; color: one.on ? Theme.accent : "transparent"; border.color: one.on ? Theme.accent : Theme.dim }
            Txt { id: name; x: Tokens.px(24); anchors.verticalCenter: parent.verticalCenter; font.pixelSize: Tokens.row; font.bold: true; color: one.on ? Theme.bright : Theme.muted; text: one.head }
            Txt { anchors.left: name.right; anchors.leftMargin: Tokens.s5; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: one.warns ? Theme.warn : Theme.muted; text: one.note }
        }
        Go { id: more; visible: one.action !== ""; anchors.right: parent.right; y: Tokens.px(2); text: one.action; onClicked: one.acted() }
        Column {
            id: inside
            x: Tokens.px(24)
            y: top.height + Tokens.s2
            width: parent.width - x
            spacing: Tokens.s2
            opacity: one.on ? 1 : 0.4
        }
    }
    component Go: ListRow {
        id: go
        property alias text: word.text
        width: word.implicitWidth
        height: Tokens.px(20)
        navigable: true
        Txt { id: word; anchors.verticalCenter: parent.verticalCenter; role: "caption"; font.bold: true; color: go.hovered ? Theme.bright : Theme.accent }
    }
}
