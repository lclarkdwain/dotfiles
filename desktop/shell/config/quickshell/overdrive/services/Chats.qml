pragma Singleton
// Chats about a project in which nothing is built, those without one (ADR 0026), and pieces of work, which have a
// report (ADR 0027). Reads and writes only through `overdrive agent chat`
import QtQuick
import Quickshell
import Quickshell.Io
import qs.theme

Singleton {
    id: root

    // last used first, put away ones too
    property var list: []
    property bool known: false
    property string error: ""
    readonly property var here: list.filter(c => !c.away)
    readonly property var works: here.filter(c => c.report)
    readonly property var needing: here.filter(c => c.needs_you)

    function find(id: string): var {
        return list.find(c => c.id === id) ?? null;
    }

    // the newest work that began with what it wrote, until it says something else
    function follows(c: var): var {
        if (!c)
            return null;
        return list.filter(w => w.report && w.from === c.id && Date.parse(w.created) + 1000 > Date.parse(c.used)).sort((a, b) => Date.parse(b.created) - Date.parse(a.created))[0] ?? null;
    }
    // the work whose agent, or whose list, a separate agent came from
    function parentOf(c: var): var {
        const p = c?.report && c.from ? find(c.from) : null;
        return p?.report ? p : null;
    }
    // each work with those of its separate agents right after it: [{ chat, depth }]. Else the order stays
    function tree(all: var): var {
        const out = [];
        const above = c => {
            let p = parentOf(c);
            for (let n = 0; p && !all.includes(p); n++)
                p = n < 20 ? parentOf(p) : null;
            return p;
        };
        const add = (c, depth) => {
            out.push({ chat: c, depth: depth });
            all.filter(k => above(k) === c).forEach(k => add(k, depth + 1));
        };
        all.filter(c => !above(c)).forEach(c => add(c, 0));
        return out;
    }
    // something goes on in it, so its state will change
    function moves(c: var): bool {
        return c.report ? ["working", "needs permission", "in review", "starting", "can't tell", "news from github"].includes(c.state) || c.state === "question" && !!c.asks : busy(c);
    }
    // its session is in the middle of a turn
    function busy(c: var): bool {
        return ["working", "needs permission", "question"].includes(c?.state);
    }
    // why Claude Code cut it off
    function failure(c: var): string {
        return !c.failed ? "It was in the middle of something: the computer restarted, or it was stopped" : ({ "rate_limit": "A limit of the plan cut it off", "overloaded": "Claude was overloaded", "server_error": "Claude had a problem", "authentication_failed": "The account has to sign in again", "billing_error": "There is a problem with paying for the account" })[c.failed] ?? "An error cut it off: " + c.failed;
    }
    // why what an agent asks came to the owner, when its lead looked at it first
    function looked(c: var): string {
        const look = c?.report?.look;
        return ({ "passed": "The lead says: " + look?.advice, "wrote": "The lead wrote to it, and it still asks", "unseen": "The lead did not look at it in time", "slow": "The lead looked, and did not settle it in time", "silent": "The lead looked, and did not say anything about it", "stopped": "The lead cannot look at it now" })[look?.how] ?? "";
    }
    function say(c: var): string {
        if (c.quiet)
            return c.state === "in review" ? "ITS REVIEWER IS QUIET" : "QUIET, TAKE A LOOK";
        return ({
            "starting": "STARTING", "can't tell": "CAN'T TELL", "tell it to go on": "TELL IT TO GO ON",
            "working": "WORKING", "needs permission": "ASKS PERMISSION", "goal suggested": "SUGGESTS A GOAL", "the lead looks first": "THE LEAD LOOKS FIRST", "has its answer": "HAS ITS ANSWER", "being corrected": "BEING CORRECTED", "question": "HAS A QUESTION", "done": "DONE, TAKE A LOOK", "stopped": "STOPPED, TAKE A LOOK",
            "interrupted": "CUT OFF, CONTINUE?", "your turn": restParked(c) ? "THE REST IS PARKED" : "YOUR TURN", "in review": "IN REVIEW", "reviewed": "REVIEW READY", "checks what you did": "CHECKS WHAT YOU DID", "something is missing": "STILL MISSING", "merged": due(c).length ? "LEFT FOR YOU" : allDone(c) ? "ALL DONE" : restParked(c) ? "THE REST IS PARKED" : "MERGED", "next is open": merged(c.left) ? "MERGED, NOT ALL DONE" : "NEXT TASK IS READY", "pull request": "PULL REQUEST", "pull request closed": "PULL REQUEST CLOSED", "not started": "COULD NOT START",
            "feedback": "NEW FEEDBACK", "news from github": "READS FEEDBACK", "others wrote": "OTHERS WROTE", "ready to send": "READY TO SEND", "approved": "APPROVED, MERGE IT", "in merge queue": "IN THE MERGE QUEUE",
            "agent suggested": c.report?.lead_why ? "SUGGESTS TO LEAD" : "SUGGESTS ANOTHER AGENT", "a line needs your yes": "A LINE NEEDS YOUR YES", "waits for its agents": "OTHERS BUILD", "waits for the lead": c.report?.objection ? "DISAGREES WITH THE LEAD" : "ASKED THE LEAD", "the lead looks at it": "STOPPED, THE LEAD LOOKS", "goes on soon": "GOES ON SOON", "waits for more news": "WAITS FOR MORE NEWS", "waits its turn": "WAITS ITS TURN", "waits for the plan": "WAITS FOR THE PLAN", "waits for its helpers": "ITS HELPERS WORK", "waits for somebody else": "WAITS FOR SOMEBODY ELSE"
        })[c.state] ?? (c.state ?? "").toUpperCase();
    }
    // its own tasks that are merged, and the lines that separate agents merged
    function merged(left: var): int {
        return (left?.merged ?? 0) + (left?.others ?? 0);
    }
    function parked(c: var): var {
        return (c?.left?.aside ?? []).filter(l => l.state === "parked");
    }
    // what is left for the owner to do, without what its agent checks now
    function due(c: var): var {
        return (c?.steps ?? []).filter(s => !s.checking);
    }
    // nothing is left but what was agreed to leave for now
    function restParked(c: var): bool {
        return c?.left?.rest === "parked";
    }
    // what a parked or dropped line says about that
    function asideText(l: var): string {
        const a = l?.aside ?? ({});
        return (a.lead ? "The lead noted this, as you agreed" : a.agent ? "The agent noted this, as you agreed" : "You did this") + (a.why ? ": " + a.why : "") + (a.until ? ". Look at it again: " + a.until : "");
    }
    // nothing of the list and the goal is left. One without either only says that nobody noted more
    function allDone(c: var): bool {
        const l = c?.left;
        return !!l && l.noted && merged(l) > 0 && !l.lines?.length && !parked(c).length && !l.goal?.length;
    }
    // the line that START NEXT is for: the first one that waits for no other and for no person. While others build for a lead, one that was
    // found to fit beside them
    function next(c: var): var {
        const beside = c?.report?.lead && !c.left?.alone;
        return c?.left?.lines?.find(l => l.state === "open" && !l.person && !l.ask && (beside ? l.check === "free" : !l.waits?.length)) ?? null;
    }
    // whether its Claude runs, which is apart from how the work stands: what is closed goes on with the next message
    function runs(c: var): string {
        return c?.away ? "" : ({ "at work": "RUNS", "in a terminal": "RUNS IN A TERMINAL", "at rest": "RUNS, AT REST", "unknown": "" })[c?.runs ?? ""] ?? "CLOSED";
    }
    function closable(c: var): bool {
        return c?.runs === "at rest" && !c.away && !Tasks.busy["chat:" + c.id];
    }
    // the one that was told to close last, and why it did not
    property string closing: ""
    readonly property string notClosed: Tasks.ended[closing]?.bad ? Tasks.ended[closing].text : ""
    function close(c: var): void {
        closing = "chat:" + c.id;
        Tasks.run("chat:" + c.id, "Closing it", ["close", c.id], "chat");
    }
    // how far it is, in a few words
    function count(c: var): var {
        const l = c?.left, open = l?.goal?.length ?? 0, many = l?.lines?.length ?? 0, n = root.merged(l), all = c?.report?.goal?.length ?? 0;
        const merged = n + (n === 1 ? " task merged" : " tasks merged"), todo = (many ? ", " + many + " to do" : "") + (parked(c).length ? ", " + parked(c).length + " parked" : "");
        return merged + todo + (all ? ". " + (all - open) + " of " + all + " points of the goal are reached" : "");
    }
    // the task a work is at, "" when that says no more than its title
    function at(c: var): string {
        const t = (c.tasks ?? []).map(id => Tasks.find(id)).find(t => t?.work && !t.closed && !Tasks.merged(t));
        return t && t.title !== c.title ? t.title : "";
    }
    // when one that waits for the plan is tried again
    function until(c: var): string {
        const at = new Date(c.report?.waits_until ?? 0), today = at.toDateString() === new Date().toDateString();
        return Qt.formatDateTime(at, today ? "HH:mm" : "dddd HH:mm");
    }
    // how a work stands, in one line
    function line(c: var): string {
        if (c.quiet && !c.away)
            return (c.state === "in review" ? "Its reviewer: " : "") + Tasks.silence(c.quiet);
        if (!c.report)
            return ({ "working": "At work", "needs permission": "It wants to do something and asks you first", "question": c.asks || "It shows a question", "interrupted": failure(c) })[c.state] ?? Tasks.plain(c.message ?? "").trim().split("\n")[0];
        const r = c.report, t = (c.tasks ?? []).map(id => Tasks.find(id)).filter(t => t?.work && !t.closed).sort((a, b) => Tasks.merged(a) - Tasks.merged(b))[0] ?? null, hub = t?.github, pr = "#" + (t?.pull_request ?? "");
        const first = text => Tasks.plain(text ?? "").trim().split("\n")[0];
        const many = (n, what) => n + " " + what + (n === 1 ? "" : "s");
        switch (c.away ? "" : c.state) {
        case "working": return (r.now || "At work") + (r.helpers?.length ? ". " + many(r.helpers.length, "helper") : "");
        case "needs permission": return "It wants to do something and asks you first";
        case "goal suggested": return (r.goal?.length ? "It wants to change the goal" + (r.suggested?.why ? ": " + r.suggested.why : "") : "It suggests a goal with " + many(r.suggested?.items?.length ?? 0, "point")) + (r.asks ? ". It also asks: " + r.asks : "");
        case "has its answer": return "The lead answered it, and it goes on by itself in a moment";
        case "the lead looks first": return r.suggested ? "It suggests " + (r.goal?.length ? "a change of the goal" : "a goal") : "It asks: " + (r.asks ?? "");
        case "being corrected": return (r.asks_lead ? "It talks with the lead about " : "The lead wrote to it about ") + (r.suggested ? "the goal it suggests" : "what it asks you") + ". It comes back to you by itself" + (r.waits === "waits for the plan" ? ", after " + until(c) : "");
        case "agent suggested": return r.lead_why ? "It suggests to lead, and to have others build: " + r.lead_why : "It suggests another agent: " + (r.wants ?? []).map(w => w.title).join(", ");
        case "question": return r.asks || c.asks || "";
        case "in review": return "A fresh reviewer checks the result";
        case "waits its turn": return r.start && !r.first && parentOf(c)?.report?.paused ? "Held back, as you paused new starts" : (c.place === 1 ? "Next in the queue. " : c.place ? "Number " + c.place + " in the queue. " : "") + "Starts by itself when fewer others work";
        case "waits for its helpers": return "Goes on when its helpers are done";
        case "waits for somebody else": return "Goes on when " + r.awaits.map(a => "#" + a.url.split("/").pop()).join(" and ") + (r.awaits.length === 1 ? " is" : " are") + " merged or closed";
        case "stopped": return first(r.asks_lead ? "It asked the lead and got no answer: " + r.asks_lead : c.failed ? failure(c) : c.message);
        case "a line needs your yes": return "Beyond the goal: " + c.left.lines.filter(l => l.ask).map(l => l.text).join(", ");
        case "waits for its agents": return c.left.lines.filter(l => l.state === "started").map(l => l.text).join(", ") + (c.left.lines.filter(l => l.state === "started").length === 1 ? " is" : " are") + " being built";
        case "waits for the lead": return (r.objection ? "It objects: " : "It asked: ") + (r.asks_lead ?? "");
        case "the lead looks at it": return "It stopped. The lead helps it, or asks you";
        case "goes on soon": return failure(c) + ". It goes on by itself in a moment";
        case "waits for more news": return "Has news that is not urgent. Hears it with what else comes, by " + until(c);
        case "waits for the plan": return "The plan is used up. Goes on after " + until(c);
        case "next is open": return next(c) ? "Next: " + next(c).text : c.left.goal.every(g => g.you || g.apart || g.waits) ? "The goal waits for your look" : count(c);
        case "something is missing": return "Still missing: " + first(due(c).find(s => s.missing)?.missing);
        case "merged": {
            const s = due(c).find(s => s.missing) ?? due(c)[0];
            if (!s)
                return allDone(c) ? "All done" : restLine(c);
            return s.missing ? "Still missing: " + first(s.missing) : Tasks.doubt({ after_merging_doubt: s.doubt }) ? "Merged. Ask its agent what is left to do: the steps may be out of date" : "You still have to: " + first(s.text);
        }
        case "checks what you did": return "You said that you did it. The agent looks, and says if something is missing";
        case "your turn": return restParked(c) ? parkedLine(c) : first(r.finished || c.message);
        case "pull request": {
            const checks = ({ "passed": "Checks passed", "running": "Checks are running", "waiting": "A check waits for somebody", "cut off": "A check was cut off, not failed. Run it again there", "failed": "A check failed" })[hub?.ci];
            if (hub?.automatic)
                return "GitHub merges " + pr + " by itself as soon as it may" + (checks ? ". " + checks : "");
            return (hub?.asked?.length ? hub.asked.join(" and ") + (hub.asked.length === 1 ? " has" : " have") + " to review " + pr : pr + " waits for others") + (checks ? ". " + checks : "");
        }
        case "ready to send": return "Work and replies for " + pr + " are ready. Send them?";
        case "feedback": case "news from github": return many((r.findings ?? []).filter(f => !f.answer && !f.held).length, "new finding") + " on " + pr;
        case "others wrote": return many((r.findings ?? []).filter(f => !f.answer && f.held).length, "comment") + " by others on " + pr + ". Should the agent look?";
        case "approved": return pr + " is approved. " + (hub?.out ? "It left the merge queue. Put it in again on GitHub" : "Merge it on GitHub");
        case "in merge queue": return hub?.queue?.stuck ? pr + " cannot be merged as it is in the queue. Look on GitHub" : pr + " is at place " + (hub?.queue?.place ?? "?") + " of the merge queue. GitHub merges it";
        case "pull request closed": return pr + " was closed without merging";
        case "tell it to go on": return "It has not heard the latest yet. Write \"go on\" in its chat";
        case "interrupted": return "It was cut off. Tell it to go on";
        case "starting": return "It is being set up";
        case "reviewed": return "The review is there. The agent has not read it yet";
        case "done": case "can't tell": return first(r.finished || c.message);
        case "not started": return first(t?.problem) || "Its task could not start";
        }
        return first(r.finished || c.message);
    }
    // merged, and why nothing of the rest can start
    function restLine(c: var): string {
        switch (c.left?.rest ?? "") {
        case "parked": return parkedLine(c);
        case "person": return "Merged. The rest waits for " + c.left.lines[0].person;
        case "building": return "Merged. " + (c.left.lines.some(l => l.waits?.length) ? "The rest waits for another agent" : "Another agent builds the rest");
        case "waits": return "Merged. The rest waits, see for what on its page";
        }
        return "Merged. Nothing else is noted";
    }
    function parkedLine(c: var): string {
        const l = parked(c), behind = c.left.lines?.length ?? 0, until = l.find(p => p.aside?.until)?.aside.until;
        return "Parked: " + l.map(p => p.text).join(", ") + (behind ? ". " + behind + (behind === 1 ? " other task waits" : " other tasks wait") + " for that" : "") + (until ? ". Look again: " + until : "");
    }
    // who stands for a point of the goal, for the small squares: { tone, fill }
    function square(i: var): var {
        const good = ["proven", "reviewer", "seen"].includes(i.vouch);
        return i.parked && !good ? { tone: Theme.dim, fill: false } : i.stale ? { tone: Theme.muted, fill: false } : good ? { tone: Theme.accent, fill: true } : ["failed", "not met"].includes(i.vouch) ? { tone: Theme.alert, fill: false }
            : ["agent", "you"].includes(i.vouch) ? { tone: Theme.warn, fill: false } : { tone: Theme.dim, fill: false };
    }
    // who waits until fewer others work, in the order in which they start
    readonly property var queue: works.filter(c => c.place).sort((a, b) => a.place - b.place)
    // who is at work, which is noted only while somebody is in the queue
    readonly property var places: works.filter(c => c.busy)
    // a chat that was looked at is only there
    function doing(c: var): string {
        return c && (c.report || busy(c) || c.needs_you) ? say(c) : "";
    }
    function wrote(c: var): string {
        return !c.task ? "" : follows(c) ? "WORK STARTED" : "WROTE A TASK";
    }

    property string raw: ""
    property bool again: false
    // the work whose page is shown gets its whole record; the others only what a list shows, which is a tenth of it
    readonly property string shown: Agents.open && Agents.page.startsWith("chat:") ? Agents.page.slice(5) : ""
    onShownChanged: load()
    function load(): void {
        if (listP.running)
            again = true;
        else
            listP.running = true;
    }
    Process {
        id: listP
        command: ["overdrive", "--json", "agent", "chat", "list", "--all", ...(root.shown ? ["--full", root.shown] : ["--slim"])]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Agents.parse(text), ok = env?.exit === 0;
                root.error = ok ? Agents.notes(env, "warning").join("\n") : Agents.errorsOf(env);
                // the same answer again must not rebuild the lists under the user's hands
                const now = ok ? JSON.stringify(env.data) : root.raw;
                if (now !== root.raw) {
                    root.tell(root.known && ok ? env.data : []);
                    root.raw = now;
                    root.list = env.data;
                }
                root.known = true;
            }
        }
        onRunningChanged: if (!running && root.again) {
            root.again = false;
            Qt.callLater(root.load);
        }
    }
    // a chat goes on without its terminal, so it has to say when it is done or asks something
    function tell(now: var): void {
        for (const c of now) {
            const before = find(c.id);
            // open in a terminal is not seen: that may be hidden
            const looks = c.open && Agents.showing;
            if (c.report) {
                if (before && (before.state !== c.state || c.quiet && !before.quiet) && (c.needs_you || c.state === "your turn") && !(c.state === "next is open" && ["merged", "your turn"].includes(before.state)) && !looks && !c.away)
                    show(c, (c.report.lead && c.state === "stopped" ? "The lead stopped, so nobody helps the others" : say(c).charAt(0) + say(c).slice(1).toLowerCase()) + (c.state === "stopped" && c.failed ? ". " + failure(c) : ""));
                continue;
            }
            // a short turn may begin and end between two looks
            if (before && c.needs_you && (before.state !== c.state || before.used !== c.used || c.quiet && !before.quiet) && !looks)
                show(c, say(c).charAt(0) + say(c).slice(1).toLowerCase());
        }
    }
    // what a chat said in a terminal that is in sight has been seen
    readonly property var inSight: Agents.showing ? here.filter(c => !c.report && c.open && c.needs_you && !busy(c)) : []
    onInSightChanged: if (inSight.length) sight.restart()
    Timer { id: sight; interval: 1000; onTriggered: root.inSight.forEach(c => root.see(c.id)) }
    function see(id: string): void {
        // not detached: Overdrive tells the owner from an agent by what started it
        Jobs.act("Noting that you saw a chat", ["overdrive", "agent", "chat", "seen", id]);
    }
    function show(c: var, what: string): void {
        if (Agents.open && Agents.showing && Agents.page === "chat:" + c.id)
            return;
        Quickshell.execDetached(["sh", "-c", '[ "$(notify-send -a overdrive -A open=Open -- "$1" "$2")" = open ] && exec qs -c overdrive ipc call agents show "chat:$3"', "sh", c.title, what, c.id]);
    }
    // a work stands where its task stands
    Connections {
        target: Tasks
        function onListChanged() { if (root.works.length) settle.restart(); }
    }
    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/chats.changed"
        watchChanges: true
        printErrors: false
        onFileChanged: {
            reload();
            root.load();
            settle.restart();
        }
    }
    // a hook runs while its session still counts as busy
    Timer { id: settle; interval: 3000; onTriggered: root.load() }
    // nothing tells when its terminal is closed, or when a session dies
    // nor when what an agent at rest left running no longer keeps it from being closed
    Timer { interval: 60000; repeat: true; running: Agents.open && Agents.showing && root.here.some(c => c.runs === "at work" && !root.moves(c)); onTriggered: root.load() }
    Timer { interval: 5000; repeat: true; running: Agents.open && Agents.showing && root.here.some(c => c.open || root.moves(c)); onTriggered: root.load() }
    Timer { interval: 30000; repeat: true; running: root.here.some(c => root.moves(c)); onTriggered: root.load() }
    Component.onCompleted: load()

    // edits: Claude as usual, which may change the project's files
    function start(project: string, edits: bool): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", ...(edits ? ["--edits"] : []), "--project", Agents.project(project).path]);
    }
    // worktree: one that is there already, to go on in
    // lead: its agent leads from the first message, and does not ask whether it should
    function work(project: string, worktree = "", lead = false): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", "--work", ...(lead ? ["--lead"] : []), ...(worktree ? ["--worktree", worktree] : ["--project", Agents.project(project).path])]);
    }
    function startOn(account: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", "--account", account]);
    }
    function resume(id: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "open", "--mark", id]);
    }
    function putAway(id: string): void {
        Jobs.act("Putting the chat away", ["overdrive", "agent", "chat", "away", id]);
    }
    // the chat goes on as a piece of work; one without a project starts it in project, with exactly text
    function makeWork(c: var, project: string, text: string): void {
        Tasks.run("chat:" + c.id, "Making it work", ["work", ...(c.repo ? [] : ["--project", Agents.project(project).path]), "--", c.id, ...(c.repo ? [] : [text])], "chat");
    }
}
