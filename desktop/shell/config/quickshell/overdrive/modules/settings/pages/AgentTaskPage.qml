// One task: how its bots are doing, what the reviewer found, what changed, and the ways to finish it
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string ident: Agents.page.replace(/^task:/, "")
    readonly property var task: Tasks.find(ident)
    readonly property string state_: task?.state ?? ""
    readonly property bool closed: !!task?.closed
    readonly property var detail: Tasks.details[ident] ?? null
    readonly property string busy: Tasks.busy[ident] ?? ""
    readonly property var files: detail?.files ?? []
    // "hash subject", newest first
    readonly property var commits: detail?.commits ?? []
    readonly property var loose: closed ? [] : detail?.uncommitted ?? []
    // what the forms below ask: "change", "bot", "pr", "merge", "undo", "finish", "discard"
    property string form: ""
    Component.onCompleted: {
        form = Agents.form;
        Agents.form = "";
    }
    // the agent of a piece of work does it, and that has a page of its own
    readonly property bool work: task?.work === true
    readonly property string who: work ? "agent" : "builder"

    readonly property var report: work ? chat?.report ?? null : null
    // a command that proves the goal failed on the newest commit
    readonly property bool unproven: (report?.goal ?? []).some(i => i.vouch === "failed" && !i.later)
    // what is still loose about a work, read before it goes to others
    readonly property var loosely: {
        const goal = report?.goal ?? [], open = (report?.findings ?? []).filter(f => !f.answer || f.answer === "owner").length;
        const n = who => goal.filter(i => !i.stale && who.includes(i.vouch)).length;
        const all = [];
        if (goal.some(i => i.run))
            all.push("The goal's commands run again where the code changed. If one fails, it stops there");
        if (goal.length)
            all.push("Of " + many(goal.length, "point").toLowerCase() + " of the goal: " + [[n(["proven"]), "proven"], [n(["reviewer"]), "seen by the reviewer"], [n(["seen"]), "checked by you"], [n(["agent"]), "only the agent says so"], [n(["you"]), "you still have to check"], [goal.filter(i => !i.stale && ["failed", "not met"].includes(i.vouch)).length, "failed"], [goal.filter(i => i.stale || i.vouch === "open").length, "not shown yet"]].filter(p => p[0]).map(p => p[0] + " " + p[1]).join(", "));
        if (open)
            all.push(many(open, "finding").toLowerCase() + (open === 1 ? " is" : " are") + " still open");
        return all;
    }

    readonly property bool cleanable: form === "finish" && state_ === "merged" && !task.adopted
    readonly property bool started: task !== null && !["starting", "not started"].includes(state_)
    readonly property bool talking: ["working", "in review", "needs permission", "starting", "can't tell"].includes(state_)
    readonly property bool hasPR: (task?.pull_request ?? 0) > 0 && state_ !== "pull request closed"
    readonly property bool canPropose: started && !closed && !talking && state_ !== "question" && !hasPR && !task.untold && (detail?.pending ?? (detail?.commits.length ?? 0) > 0) && loose.length === 0
    // commits the open pull request does not have
    // a work sends them with its replies, from its own page
    readonly property int unsent: !work && state_ === "pull request" && loose.length === 0 ? detail?.unsent ?? 0 : 0
    // the project lets a task into its main branch without a pull request
    readonly property bool canMerge: canPropose && task.merge === true
    // how it goes there: as the project is set, until another way is picked for this merge. "" with a program that does not know it yet
    property string pickedWay: ""
    onFormChanged: pickedWay = ""
    readonly property bool sending: ["pr", "merge"].includes(form)
    onSendingChanged: {
        anew = false;
        if (sending)
            Tasks.inspect(ident);
    }
    // how the review stands, read again since the form opened
    property bool anew: false
    readonly property var looked: anew ? detail?.looked ?? null : { text: "Reading how the review stands…", fine: true }
    Connections {
        target: Tasks
        function onInspected(id) {
            if (id === root.ident)
                root.anew = true;
        }
    }
    readonly property string mergeWay: pickedWay || (task?.merge_as ?? "")
    readonly property string mergeTitle: Redact.mask(task?.pull_request_title || task?.title || "")
    // what the main branch's history shows then, newest first
    readonly property var mergeGets: {
        const own = (detail?.commits ?? []).map(c => Redact.mask(c.replace(/^\S+ /, "")));
        return mergeWay === "commits" ? own : mergeWay === "one" ? [own.length === 1 ? own[0] : mergeTitle] : ["Merge branch '" + (task?.branch ?? "") + "'", ...own];
    }
    readonly property var mergeArgs: ["merge", ident, ...(pickedWay ? ["--as", pickedWay] : [])]
    readonly property bool mergeOff: canPropose && !canMerge && !!task.project
    readonly property var review: closed ? null : task?.review ?? null
    // a work's agent takes up what a reviewer found by itself
    readonly property bool reviewed: !work && state_ === "reviewed"
    readonly property var findings: review?.findings ?? []
    readonly property bool wantsFix: reviewed && findings.some(f => f.must)
    readonly property bool canReview: started && !closed && !talking && state_ !== "question" && detail?.pending === true && loose.length === 0
        && !(reviewed && review.state === "done" && !review.stale)
    // what is typed for its bot
    readonly property string typed: (Tasks.drafts[ident] ?? "").trim()
    // what the builder says has to be done then
    readonly property string merging: (task?.after_merging ?? "").trim()
    readonly property bool untold: !closed && task?.untold === true
    // from the chat about it; no longer once a follow-up has taken it
    readonly property var idea: !work && started && !talking && task.suggest && !Tasks.list.some(t => t.after === ident) ? task.suggest : null
    function take() {
        if (idea.who === "reviewer") {
            form = "bot";
        } else if (idea.who === "builder" && canChange) {
            const key = ident + ":change", now = Tasks.drafts[key] ?? "";
            if (!now.includes(idea.text))
                Tasks.set("drafts", key, now ? now + "\n\n" + idea.text : idea.text);
            form = "change";
        } else {
            Chats.work(task.project);
        }
    }
    // its chat is gone, also when a review is what the state tells of
    readonly property bool noBot: state_ === "chat gone" || state_ === "reviewed" && task.no_bot === true
    readonly property bool canChange: started && !work && !closed && !task.no_bot && !["merged", "can't tell"].includes(state_)
    readonly property string what: task?.plan ? "PLAN" : "TASK"
    // findings ticked to go back, by their place in the list
    property var picked: []
    readonly property string round: (review?.commit ?? "") + (review?.since ?? "")
    onRoundChanged: picked = (review?.findings ?? []).map((f, i) => f.must ? i : -1).filter(i => i >= 0)
    readonly property string base: (task?.base ?? "").toUpperCase()
    // put away ones too
    readonly property var chat: task?.chat ? Chats.find(task.chat) : null
    readonly property var before: task?.after ? Tasks.find(task.after) : null

    titleRight: work || !closed && started ? inFolder : null
    Component {
        id: inFolder
        Row {
            spacing: Tokens.s3
            Button { visible: root.work && root.chat !== null; text: "BACK TO THE WORK"; primary: true; onClicked: Agents.page = "chat:" + root.chat.id }
            Button { visible: !root.closed; text: "TERMINAL"; onClicked: Projects.terminal(Agents.project(root.task.worktree), Config.agentTerminal) }
            Button { visible: !root.closed; text: "EDITOR"; onClicked: Projects.edit(Agents.project(root.task.worktree), Config.agentTerminal) }
        }
    }

    loading: busy !== "" || detail === null
    toast: Tasks.ended[ident]?.text ?? Tasks.error
    toastBad: Tasks.ended[ident]?.bad ?? true
    inForm: form !== ""
    leaveText: "GO BACK"
    function leaveForm() { form = ""; }

    // the changes follow the builder
    readonly property string moment: state_ + (task?.since ?? "")
    onMomentChanged: if (task) Tasks.inspect(ident)
    // commits come without a signal
    Timer { interval: 10000; repeat: true; running: root.state_ === "working" || root.sending; onTriggered: Tasks.inspect(root.ident) }
    Component.onDestruction: Tasks.set("ended", ident, null)

    function act(what, args) {
        form = "";
        contentY = -topMargin;
        Tasks.run(ident, what, args);
    }
    function sum(key) {
        return files.reduce((n, f) => n + Math.max(0, f[key]), 0);
    }
    function many(n, what) {
        return n + " " + what + (n === 1 ? "" : "S");
    }

    // the chat of a work is on the page of the work
    readonly property string meaning: (work ? ({
        "working": "Its agent works on it. The page of the work shows what it does.",
        "needs permission": "Its agent wants to do something and asks you first. Answer in the chat of the work.",
        "question": "Its agent cannot go on without an answer. Give it in the chat of the work.",
        "stopped": "Its agent stopped without saying why. The chat of the work shows how far it got.",
        "interrupted": "Its agent was in the middle of something: the computer restarted, or it was stopped. Tell it to go on in the chat of the work."
    })[state_] : undefined) ?? ({
        "starting": "Its worktree is being made and set up. A big project takes a minute or more.",
        "working": "You can watch it, or tell it something, in its chat.",
        "needs permission": "It wants to do something and asks you first. Answer in its chat.",
        "question": "It cannot go on without an answer. Give it in its chat.",
        "stopped": "It stopped without saying why. Its chat shows how far it got.",
        "interrupted": "It was in the middle of something: the computer restarted, or it was stopped. Open its chat and tell it to go on.",
        "chat gone": "Its chat was removed. The work is still here, and a new builder can go on with it.",
        "can't tell": "Claude Code did not say how it is doing.",
        "not started": root.task?.untrusted ? "Claude Code has to be let into this project once. Open it, answer its question and leave with /exit. New tasks then start by themselves."
            : root.task?.problem ? "" : root.work ? "It was cut off while it was set up." : "It was cut off before the builder started.",
        "wants a reviewer": "It would like a reviewer to look at this. Add one, or look at it yourself.",
        "in review": "A reviewer is looking at the work. It changes no files, and nothing can be merged until it is done.",
        "reviewed": root.wantsFix ? "What must be fixed is ticked. Send it back, or decide that it is fine as it is." : "The reviewer is done. What happens next is up to you.",
        "merged": "Its work is in " + (root.task?.base ?? "") + (root.work ? ". It is done" + (root.task?.adopted ? "." : "; its folder and branch are only in the way now.") : ". Put the task away; its folder and branch can go with it."),
        "pull request": "Its pull request is open. The task stays until that is merged or closed." + (root.unsent > 0 ? " The builder committed more since." : ""),
        "pull request closed": "Its pull request was closed without merging.",
        "finished": root.work && Tasks.merged(root.task) ? "Its work is in " + root.task.base + ", and nothing is left to do for it here." : root.task?.undo_commit ? "You put it away, and took its work out of " + root.task.base + " again." : "You put it away.", "discarded": "You discarded it. Anything it had done is on its branch."
    })[state_] ?? ""

    // ---- the builder
    SettingsSection {
        visible: root.task !== null && !root.inForm
        sign: root.task ? Tasks.tone(root.task) : Theme.accent
        title: root.task ? Tasks.say(root.task) : ""
        headerRight: Txt { role: "caption"; text: (root.task?.account ?? "").toUpperCase() + (root.task?.since ? "   " + Agents.ago(root.task.since) : "") }

        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; text: root.busy ? root.busy + "…" : root.untold && root.canChange && !root.talking ? "It has not got your last change yet. Send it again: that also makes it go on." : root.task?.quiet ? Tasks.silence(root.task.quiet) + (root.work && root.state_ === "working" ? ". Look in the chat of the work." : ". Look in its chat.") : root.meaning }
        Txt {
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: root.busy || root.task?.untrusted ? "" : Redact.mask(root.task?.problem ?? "")
        }
        Txt {
            visible: root.merging !== "" && root.busy === "" && (root.state_ === "merged" || root.closed && !!root.task?.merge_commit)
            width: parent.width
            wrapMode: Text.Wrap
            color: root.closed || Tasks.nothing(root.merging) ? Theme.fg : Theme.warn
            text: (Tasks.doubt(root.task) ? Tasks.doubt(root.task) + ", so ask the agent before you do this: " : "What to do now that it is merged: ") + Redact.mask(Tasks.plain(root.merging))
        }
        Txt {
            visible: root.untold && root.busy === "" && (root.talking || !root.canChange)
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: "The builder does not have your last change yet." + (root.canChange ? "" : " A new builder gets it.")
        }
        Txt {
            visible: root.mergeOff && root.busy === ""
            width: parent.width
            wrapMode: Text.Wrap
            text: "This project takes pull requests. Its settings can also let a task go straight into " + (root.task?.base ?? "") + "."
        }
        Txt {
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.bright
            text: ["working", "starting", "in review", "reviewed"].includes(root.state_) ? "" : Redact.mask(Tasks.plain(root.task?.message ?? ""))
        }

        Flow {
            visible: root.busy === "" && (!root.closed || !!root.task?.merge_commit || root.chat !== null)
            width: parent.width
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button {
                visible: root.state_ === "not started" && !!root.task?.untrusted
                text: "OPEN CLAUDE THERE"
                primary: true
                onClicked: Agents.claude(root.task.account, root.task.repo)
            }
            Button {
                visible: root.state_ === "not started" || root.noBot
                text: root.noBot ? "START A NEW BUILDER" : "TRY AGAIN"
                primary: !root.task?.untrusted && !root.reviewed
                onClicked: root.act("Starting", ["retry", root.ident])
            }
            Button {
                visible: !root.work && !root.closed && root.started && !root.noBot
                text: root.review ? "BUILDER'S CHAT" : "OPEN CHAT"
                primary: root.task?.needs_you === true && !root.untold && !root.canPropose && root.state_ !== "merged"
                onClicked: Tasks.chat(root.ident)
            }
            Button { visible: root.canChange && root.task.untold === true; text: "SEND THE CHANGE AGAIN"; primary: true; onClicked: root.act("Sending it to the builder", ["change", root.ident, "--again"]) }
            Button { visible: !root.work && !root.closed && root.started; text: "ASK ABOUT THIS"; onClicked: Tasks.ask(root.ident) }
            Button { visible: root.chat !== null && !root.work; text: "THE CHAT IT CAME FROM"; onClicked: Agents.page = "chat:" + root.chat.id }
            Button { visible: root.canMerge; text: "MERGE INTO " + root.base + "…"; primary: !root.wantsFix && root.state_ !== "wants a reviewer"; onClicked: root.form = "merge" }
            Button { visible: root.canPropose; text: "PULL REQUEST…"; primary: !root.canMerge && !root.wantsFix && root.state_ !== "wants a reviewer"; onClicked: root.form = "pr" }
            Button { visible: root.mergeOff; text: "PROJECT SETTINGS"; onClicked: Agents.page = "project:" + root.task.project }
            Button { visible: root.canReview; text: root.review ? "REVIEW AGAIN…" : "HAVE IT REVIEWED…"; primary: root.state_ === "wants a reviewer"; onClicked: root.form = "bot" }
            Button { visible: root.unsent > 0; text: "PUSH " + root.many(root.unsent, "NEW COMMIT"); primary: true; onClicked: root.act("Pushing", ["pr", root.ident]) }
            Button { visible: root.unsent > 0 && root.unproven; text: "PUSH ANYWAY"; confirm: true; onClicked: root.act("Pushing", ["pr", root.ident, "--anyway"]) }
            Button { visible: root.canChange; text: "CHANGE THE " + root.what + "…"; onClicked: root.form = "change" }
            Button { visible: !root.closed && !!root.task?.url; text: "OPEN ON GITHUB"; primary: root.state_ === "pull request" && root.unsent === 0; onClicked: Qt.openUrlExternally(root.task.url) }
            Button {
                // a work is put away as a whole, on its own page
                visible: !root.closed && root.started && !["working", "in review"].includes(root.state_) && (!root.work || root.state_ === "merged")
                text: !root.work ? "PUT AWAY…" : root.task.adopted ? "DONE WITH IT…" : "CLEAN UP…"
                primary: root.state_ === "merged" && !root.canPropose
                onClicked: root.form = "finish"
            }
            Button { visible: !!root.task?.merge_commit; text: "UNDO THE MERGE…"; danger: true; onClicked: root.form = "undo" }
            Button { visible: !root.closed && root.state_ !== "starting" && !(root.work && root.state_ === "merged"); text: "DISCARD…"; danger: true; enabled: root.detail !== null; onClicked: root.form = "discard" }
        }
    }

    // ---- what came out of the owner's questions
    SettingsSection {
        visible: root.idea !== null && !root.inForm
        title: "SUGGESTED IN YOUR CHAT"
        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.bright; text: Redact.mask(Tasks.plain(root.idea?.text ?? "")) }
        Flow {
            visible: root.busy === ""
            width: parent.width
            topPadding: Tokens.s3
            Button {
                readonly property string who: root.idea?.who ?? ""
                visible: who === "reviewer" ? root.canReview : who === "builder" && root.canChange || !!root.task?.project
                text: who === "reviewer" ? "ADD A REVIEWER…" : who === "builder" && root.canChange ? "SEND IT TO THE BUILDER…" : "NEW WORK HERE"
                onClicked: root.take()
            }
        }
    }

    // ---- the review
    SettingsSection {
        visible: root.review !== null && !root.inForm
        sign: root.wantsFix ? Theme.head : Theme.accent
        title: "REVIEW"
        headerRight: Txt {
            role: "caption"
            text: "COMMIT " + (root.review?.commit ?? "").slice(0, 7) + (root.state_ !== "in review" && root.review?.since ? "   " + Agents.ago(root.review.since) : "")
        }

        Txt {
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: root.review?.stale ? "Out of date: the branch or the " + root.what.toLowerCase() + " changed after this review." + (root.review.sent ? " What you ticked went to the builder." : "")
                : root.review?.sent ? "What you ticked went to the builder." : ""
        }
        Txt {
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            text: root.state_ === "in review" && root.task?.quiet ? "" : root.state_ === "in review" ? "It reads the changes and runs the project's tests. That takes a few minutes."
                : ({ "stopped": "It stopped before it was done.", "interrupted": "It was cut off: the computer restarted, or it was stopped.", "chat gone": "Its chat was removed." })[root.review?.state]
                ?? (root.review?.clean ? "It found nothing to report." : root.review?.state === "done" && root.findings.length === 0 ? "It did not give a list. Read what it says, or ask it in its chat." : "")
        }
        Txt {
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.bright
            text: root.state_ === "in review" ? "" : Redact.mask(Tasks.plain(root.review?.message ?? ""))
        }
        Repeater {
            model: root.state_ === "in review" ? [] : root.findings
            Finding {}
        }
        Repeater {
            model: root.state_ === "in review" ? [] : root.review?.unchecked ?? []
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "Could not check: " + Redact.mask(Tasks.plain(modelData)) }
        }
        Txt {
            visible: root.reviewed && root.loose.length > 0
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: "These files changed while it looked: " + Redact.mask(root.loose.slice(0, 5).map(l => l.slice(3)).join(", ")) + (root.loose.length > 5 ? " and " + (root.loose.length - 5) + " more" : "") + ". Unless you did that, move them to git's stash."
        }
        ToBot { visible: root.reviewed; lines: 2; hint: "A note for the " + root.who + ", if you like" }
        Flow {
            visible: root.busy === ""
            width: parent.width
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button {
                visible: root.reviewed
                text: root.picked.length ? "SEND " + root.picked.length + " BACK" : "SEND BACK"
                primary: enabled
                enabled: root.picked.length > 0 || root.typed !== ""
                onClicked: root.act("Sending it to the " + root.who, ["send", root.ident, ...(root.picked.length ? ["--findings", root.picked.map(i => i + 1).join(",")] : []), ...(root.typed ? ["--note=" + root.typed] : [])])
            }
            Button { visible: root.reviewed && root.loose.length > 0; text: "MOVE THEM TO THE STASH"; onClicked: root.act("Moving them", ["review", "--stash", root.ident]) }
            Button { visible: root.review?.state !== "chat gone"; text: "REVIEWER'S CHAT"; onClicked: Tasks.chat(root.ident, true) }
            Button { visible: root.state_ === "in review"; text: "STOP IT"; danger: true; onClicked: root.act("Stopping the reviewer", ["review", "--stop", root.ident]) }
        }
    }

    SettingsSection {
        visible: ["in review", "reviewed"].includes(root.state_) && !root.inForm && !!root.task?.message
        title: "WHAT THE " + root.who.toUpperCase() + " SAID"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(Tasks.plain(root.task?.message ?? "")) }
    }

    // ---- what changed
    SettingsSection {
        visible: root.started && !root.inForm && root.detail !== null && !(root.closed && root.files.length === 0 && root.commits.length === 0)
        title: "CHANGES"
        headerRight: Row {
            spacing: Tokens.s5
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.files.length ? root.many(root.files.length, "FILE") + "   +" + root.sum("added") + "  −" + root.sum("removed") : "" }
            Button {
                visible: root.files.length > 0
                text: "VIEW CHANGES"
                onClicked: Jobs.openApart("the changes", [...Config.agentTerminal, "git", "-C", root.task.repo, "-c", "core.pager=less -R", "diff", root.detail.since_commit || root.task.from, root.detail.until || "refs/heads/" + root.task.branch])
            }
        }
        Txt { visible: root.files.length === 0 && root.commits.length === 0 && root.loose.length === 0; text: "Nothing yet." }
        Txt {
            visible: root.loose.length > 0
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: "Not committed yet: " + Redact.mask(root.loose.slice(0, 5).map(l => l.slice(3)).join(", ")) + (root.loose.length > 5 ? " and " + (root.loose.length - 5) + " more" : "")
                + (root.talking ? "" : ". Ask the " + root.who + " to commit before a pull request.")
        }
        Txt {
            visible: !!root.detail?.main_moved
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: "The branch " + (root.task?.base ?? "") + " has commits here that are not on the remote and were not there when this task started. Check that they are yours."
        }
        Txt { visible: root.commits.length > 0; role: "label"; text: "COMMITS" }
        Repeater {
            model: moreCommits.open ? root.commits : root.commits.slice(0, moreCommits.first)
            Item {
                required property string modelData
                readonly property int cut: modelData.indexOf(" ")
                width: parent.width
                height: Tokens.px(22)
                Txt { width: parent.width - hash.width - Tokens.s5; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideRight; text: Redact.mask(modelData.slice(cut + 1)) }
                Txt { id: hash; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: modelData.slice(0, cut) }
            }
        }
        More { id: moreCommits; first: 5; total: root.commits.length }
        Txt { visible: root.files.length > 0; topPadding: root.commits.length ? Tokens.s4 : 0; role: "label"; text: "FILES" }
        Repeater {
            model: moreFiles.open ? root.files : root.files.slice(0, moreFiles.first)
            Item {
                required property var modelData
                width: parent.width
                height: Tokens.px(22)
                Txt { width: parent.width - counts.width - Tokens.s5; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideMiddle; text: Redact.mask(modelData.path) }
                Txt { id: counts; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: modelData.added < 0 ? "BINARY" : "+" + modelData.added + "  −" + modelData.removed }
            }
        }
        More { id: moreFiles; first: 15; total: root.files.length }
    }

    SettingsSection {
        visible: root.task !== null && !root.inForm
        title: "THE TASK"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(root.task?.goal ?? "") }
        Txt { visible: !!root.task?.plan; role: "label"; text: "THE PLAN YOU APPROVED" }
        Txt { visible: !!root.task?.plan; width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(Tasks.plain(root.task?.plan ?? "")) }
        Txt { visible: changed.count > 0; role: "label"; text: "WHAT YOU CHANGED SINCE" }
        Repeater {
            id: changed
            model: root.task?.changes ?? []
            Txt { required property string modelData; required property int index; width: parent.width; wrapMode: Text.Wrap; text: (index + 1) + ".  " + Redact.mask(modelData) }
        }
        Link { visible: root.before !== null; word: "FOLLOWS"; to: root.before }
        Repeater {
            model: Tasks.list.filter(t => t.after === root.ident)
            Link { required property var modelData; word: "FOLLOWED BY"; to: modelData }
        }
        Txt { width: parent.width; role: "caption"; text: "BRANCH  " + Redact.mask(root.task?.branch ?? "") }
        Txt { visible: !root.closed; width: parent.width; elide: Text.ElideMiddle; role: "caption"; text: "FOLDER  " + Redact.mask(root.task?.worktree ?? "") }
    }

    // ---- a change of the plan, or of the goal when there is none
    SettingsSection {
        visible: root.form === "change"
        title: "CHANGE THE " + root.what
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Say what should be different. It is kept under the " + root.what.toLowerCase() + ", and the builder and every later reviewer get it." }
        ToBot { id: change; key: root.ident + ":change"; lines: 5; hint: "In your own words" }
        Repeater {
            model: [
                ...(["working", "needs permission"].includes(root.state_) ? ["The builder is working. It is stopped first, and a command it is running is lost. Its files stay as they are"] : []),
                ...(root.state_ === "in review" ? ["The reviewer is stopped, as it checks against the old " + root.what.toLowerCase()] : root.review && !root.review.stale ? ["The last review no longer counts. You can still read it"] : []),
                "If it does not fit the work that is there, the builder asks you before it goes on"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "SEND TO THE BUILDER"; primary: enabled; enabled: root.canChange && change.text.trim() !== ""; onClicked: root.act("Sending it to the builder", ["change", root.ident, "--note=" + change.text.trim()]) }
            Button { text: "GO BACK"; onClicked: root.form = "" }
        }
    }

    // ---- another bot, which always waits for the user's yes
    SettingsSection {
        visible: root.form === "bot"
        title: root.review ? "REVIEW AGAIN" : "HAVE IT REVIEWED"
        SettingRow {
            label: "REVIEWER"
            description: "Looks at the finished work with fresh eyes, runs the tests, and lists what is wrong."
            Button { text: "START"; primary: true; enabled: root.canReview; onClicked: root.act("Starting the reviewer", ["review", root.ident]) }
        }
        Repeater {
            model: [...(root.review ? ["A new reviewer looks at everything again, and checks what you sent back"] : []), "It gets your task, what the " + root.who + " says of its work, and the changes. Not the " + root.who + "'s chat", "It runs in a sandbox: it can write only in this task's folder, and has no internet",
                "It uses the " + (root.task?.account ?? "") + " plan"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            Button { text: "GO BACK"; onClicked: root.form = "" }
        }
    }

    // ---- the pull request, read before it is sent
    SettingsSection {
        visible: root.form === "pr"
        title: "OPEN A PULL REQUEST"
        onVisibleChanged: if (visible) {
            prTitle.text = root.task.pull_request_title || root.task.title;
            prText.text = root.task.pull_request_text || root.task.goal + (root.task.message ? "\n\n" + root.task.message : "");
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Everybody who can see the project can read this. " + (root.task?.pull_request_text ? "The " + root.who + " wrote it. Change what you like." : "It starts as your words and the " + root.who + "'s last message.") }
        Txt { role: "label"; text: "TITLE" }
        Field { id: prTitle; width: parent.width; secret: true }
        Txt { role: "label"; text: "TEXT" }
        Area { id: prText; width: parent.width; lines: 8; secret: true }
        Repeater {
            model: ["Pushes the branch " + (root.task?.branch ?? "") + ", then opens a pull request into " + (root.task?.base ?? ""), root.many(root.detail?.commits.length ?? 0, "commit").toLowerCase() + ", " + root.many(root.files.length, "file").toLowerCase(), ...root.loosely, "Nothing is merged here"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: root.looked?.fine ? Theme.fg : Theme.warn; text: root.looked?.text ?? "" }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button {
                text: "OPEN PULL REQUEST"
                primary: true
                enabled: root.canPropose && prTitle.text.trim() !== "" && prText.text.trim() !== ""
                onClicked: root.act("Opening the pull request", ["pr", root.ident, "--title", prTitle.text.trim(), "--body", prText.text.trim()])
            }
            Button {
                visible: root.unproven
                text: "OPEN IT ANYWAY"
                confirm: true
                enabled: root.canPropose && prTitle.text.trim() !== "" && prText.text.trim() !== ""
                onClicked: root.act("Opening the pull request", ["pr", root.ident, "--anyway", "--title", prTitle.text.trim(), "--body", prText.text.trim()])
            }
            Button { text: "GO BACK"; onClicked: root.form = "" }
        }
    }

    SettingsSection {
        visible: root.form === "merge" || root.form === "undo"
        sign: root.form === "undo" ? Theme.head : Theme.accent
        title: root.form === "undo" ? "TAKE IT OUT OF " + root.base + " AGAIN?" : "MERGE INTO " + root.base + "?"
        Txt {
            visible: root.form === "merge"
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.bright
            text: root.mergeTitle
        }
        Column {
            visible: root.form === "merge" && root.mergeWay !== ""
            width: parent.width
            spacing: Tokens.s3
            Txt { role: "label"; text: "WHAT " + root.base + " GETS" }
            Row {
                spacing: Tokens.s3
                Repeater {
                    model: Agents.mergeWays
                    Button {
                        required property var modelData
                        text: modelData.name
                        primary: root.mergeWay === modelData.id
                        onClicked: root.pickedWay = modelData.id
                    }
                }
            }
            Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: (Agents.mergeWays.find(w => w.id === root.mergeWay)?.text ?? "") + (root.mergeWay === "commits" ? ". If they do not fit there one by one, they go in as one" : "") }
            Item {
                width: parent.width
                height: gets.height
                Rectangle { x: Tokens.s3; width: 1; height: parent.height; color: Qt.alpha(Theme.accent, 0.6) }
                Column {
                    id: gets
                    width: parent.width
                    Repeater {
                        model: root.mergeGets.slice(0, 8).concat(root.mergeGets.length > 8 ? ["and " + (root.mergeGets.length - 8) + " more"] : [])
                        Item {
                            id: got
                            required property string modelData
                            width: parent.width
                            height: Tokens.px(22)
                            Rectangle { anchors.verticalCenter: parent.verticalCenter; width: 2 * Tokens.s3 + 1; height: 1; color: Theme.accent }
                            Txt { x: Tokens.px(24); width: parent.width - x; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideRight; text: got.modelData }
                        }
                    }
                }
            }
        }
        Repeater {
            model: root.form === "merge" ? [
                root.many(root.detail?.commits.length ?? 0, "commit").toLowerCase() + ", " + root.many(root.files.length, "file").toLowerCase(),
                "The newest " + root.task.base + " is brought into its branch first. If they clash, nothing is merged",
                "The project's checks, if it has any, run on both together",
                "Then " + root.task.base + " changes, here and on the remote",
                ...root.loosely,
                ...(root.merging ? [(Tasks.doubt(root.task) ? "What to do after that may be out of date, so ask the agent first. " + Tasks.doubt(root.task) + ": " : "What you have to do after that: ") + Redact.mask(Tasks.plain(root.merging))] : [])
            ] : root.form === "undo" ? [
                "A new commit reverses the work, here and on the remote. Nothing is erased",
                "If later work changed the same lines, nothing is undone",
                ...(root.closed ? [] : ["The work stays on the branch, so the builder can mend it"])
            ] : []
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: root.looked?.fine ? Theme.fg : Theme.warn; text: root.form === "merge" ? root.looked?.text ?? "" : "" }
        Txt {
            visible: root.detail?.live === true
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.warn
            text: "This is the desktop you are using. It changes right away."
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button {
                visible: root.form === "merge"
                text: "MERGE"
                primary: true
                enabled: root.canMerge
                onClicked: root.act("Merging", root.mergeArgs)
            }
            Button { visible: root.form === "merge" && root.unproven; text: "MERGE ANYWAY"; confirm: true; enabled: root.canMerge; onClicked: root.act("Merging", [...root.mergeArgs, "--anyway"]) }
            Button { text: "GO BACK"; primary: root.form === "undo"; onClicked: root.form = "" }
            Button { visible: root.form === "undo"; text: "UNDO THE MERGE"; danger: true; onClicked: root.act("Undoing it", ["undo", root.ident]) }
        }
    }

    SettingsSection {
        visible: root.form === "finish" || root.form === "discard"
        sign: Theme.head
        title: root.form === "discard" ? "DISCARD THIS TASK?" : !root.work ? "PUT IT AWAY?" : root.task?.adopted ? "DONE WITH THIS TASK?" : "CLEAN UP THIS TASK?"
        Repeater {
            model: root.form === "" ? [] : [
                root.work ? (root.form === "discard" ? "Its agent stays, and hears of it" : "Its chat and the work go on") : "Its builder is stopped",
                ...(root.cleanable ? ["Its folder goes, unless something in it would be lost", "The branch " + root.task.branch + " goes, here and on the remote. Its work is merged"]
                    : root.form === "finish" && root.state_ === "merged" ? ["The worktree was there before the task, so it stays, with its branch"]
                    : root.form === "finish" ? ["Its work is not merged", "The worktree and the branch stay"]
                    : root.task.adopted ? ["The worktree was there before the task, so it stays as it is"]
                    : [
                        "The folder goes, with everything git ignores in it",
                        ...(root.loose.length ? [root.many(root.loose.length, "file").toLowerCase() + " not committed: saved on the branch first"] : []),
                        ...(root.files.length || root.loose.length ? ["The branch " + root.task.branch + " stays, with the work on it"] : ["It changed nothing, so nothing is lost"])
                    ]),
                ...(root.state_ === "pull request" ? ["The pull request stays open"] : [])
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; primary: !root.cleanable; onClicked: root.form = "" }
            Button {
                visible: root.cleanable
                text: root.work ? "CLEAN UP" : "PUT AWAY AND CLEAN UP"
                primary: true
                onClicked: root.act("Cleaning up", ["finish", "--clean", root.ident])
            }
            Button {
                text: root.form === "discard" ? "DISCARD" : root.cleanable ? "KEEP FOLDER AND BRANCH" : root.work ? "DONE" : "PUT AWAY"
                danger: !root.cleanable && root.state_ !== "merged"
                onClicked: root.form === "discard" ? root.act("Discarding it", ["discard", root.ident]) : root.act("Putting it away", ["finish", root.ident])
            }
        }
    }

    // a message for the task's bot, kept until it was sent
    component ToBot: Area {
        property string key: root.ident
        readonly property string kept: Tasks.drafts[key] ?? ""
        width: parent ? parent.width : 0
        secret: true
        enabled: root.busy === ""
        Component.onCompleted: text = kept
        onKeptChanged: if (text !== kept) text = kept
        onTextChanged: if (text !== kept) Tasks.set("drafts", key, text)
    }
    // under a list that shows its first rows only: opens the rest, and folds it again
    component More: ListRow {
        id: more
        required property int first
        required property int total
        property bool open: false
        // folding moves this row up, maybe out of sight: follow it once it has moved
        property bool folding: false
        visible: total > first
        width: parent ? parent.width : 0
        height: Tokens.px(24)
        navigable: true
        onClicked: {
            folding = open;
            open = !open;
        }
        onYChanged: if (folding) {
            folding = false;
            KeyNav.show(more);
        }
        Txt { x: Tokens.s2; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: more.hovered ? Theme.bright : Theme.muted; text: more.open ? "⌄ SHOW FEWER" : "› AND " + (more.total - more.first) + " MORE" }
    }
    component Link: ListRow {
        id: link
        property string word
        property var to
        width: parent ? parent.width : 0
        height: Tokens.px(24)
        navigable: true
        onClicked: Agents.page = "task:" + to.id
        Txt { id: what; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: link.word }
        Txt { anchors.left: what.right; anchors.leftMargin: Tokens.s4; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideRight; font.bold: true; color: link.hovered ? Theme.bright : Theme.accent; text: "› " + Redact.mask(link.to?.title ?? "") }
    }
    component Finding: ListRow {
        id: finding
        required property var modelData
        required property int index
        readonly property bool on: root.picked.includes(index)
        width: parent ? parent.width : 0
        height: words.height + Tokens.s4
        navigable: root.reviewed
        enabled: root.reviewed
        onClicked: root.picked = on ? root.picked.filter(i => i !== index) : root.picked.concat([index]).sort((a, b) => a - b)
        Rectangle {
            id: box
            visible: root.reviewed
            y: words.y + Tokens.px(2)
            width: Tokens.px(13)
            height: width
            color: finding.on ? Theme.accent : "transparent"
            border.color: finding.on ? Theme.accent : Theme.dim
        }
        Txt { id: kind; anchors.left: box.right; anchors.leftMargin: Tokens.s4; y: words.y; width: Tokens.px(70); role: "caption"; color: finding.modelData.must ? Theme.head : Theme.muted; text: finding.modelData.must ? "MUST FIX" : "MINOR" }
        Column {
            id: words
            anchors.left: kind.right
            anchors.right: parent.right
            y: Tokens.s2
            Txt { width: parent.width; wrapMode: Text.Wrap; color: finding.on ? Theme.bright : Theme.fg; text: Redact.mask(Tasks.plain(finding.modelData.text)) }
            Txt { width: parent.width; elide: Text.ElideMiddle; role: "caption"; text: Redact.mask(finding.modelData.where) }
        }
    }
}
