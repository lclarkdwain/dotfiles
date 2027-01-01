// One piece of work: what is next, the goal, what its agent does and decided, and its tasks (ADR 0027)
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string ident: Agents.page.replace(/^chat:/, "")
    readonly property var chat: Chats.find(ident)
    readonly property var report: chat?.report ?? ({})
    readonly property string state_: chat?.state ?? ""
    readonly property bool working: state_ === "working"
    readonly property var goal: report.goal ?? []
    // not while the lead has it corrected, as it is about to change
    readonly property var wish: report.corrected ? null : report.suggested ?? null
    // newest first
    readonly property var tasks: (chat?.tasks ?? []).map(id => Tasks.find(id)).filter(t => t?.work)
    // the latest, and one that is not merged before the others; one that was cleaned up or discarded is history
    readonly property var task: unmerged[0] ?? tasks.find(t => !t.closed) ?? null
    // the newest one, when it ended without changes
    readonly property var idle: tasks[0]?.state === "unchanged" ? tasks[0] : null
    readonly property bool ownIdle: idle !== null && (task === null || Tasks.merged(task))
    readonly property var unmerged: tasks.filter(t => !t.closed && t.state !== "merged" && !Tasks.merged(t))
    readonly property var over: tasks.filter(t => !t.closed && Tasks.merged(t))
    readonly property var cleanable: tasks.filter(t => !t.closed && Tasks.merged(t) && !t.adopted)
    // what is left once no task is unfinished, as cmd_agent_later.go counts it
    readonly property var rest: chat?.left ?? ({ merged: 0, lines: [], goal: [], noted: false })
    readonly property var lines: rest.lines ?? []
    // what was agreed to leave for now, and what is not needed any more
    readonly property var parked: Chats.parked(chat)
    readonly property var dropped: (rest.aside ?? []).filter(l => l.state === "dropped")
    // the line that is about to be parked or dropped: the form is "aside:NUMBER:HOW:WORK". The board also has the lists of other agents
    // a tab is there while it has something to show
    property string tab: "now"
    readonly property bool hasReview: findings.length > 0 || review !== null && state_ !== "in review" || hub !== null
    readonly property bool hasHistory: talk.them.length + decided.them.length + settled.them.length > 0
    readonly property var tabNames: ["now", ...(hasReview ? ["review"] : []), ...(hasHistory ? ["history"] : [])]
    readonly property string shownTab: tabNames.includes(tab) ? tab : "now"
    // findings that wait are why one opens a work then
    function firstTab() {
        tab = ["feedback", "others wrote"].includes(state_) ? "review" : "now";
    }
    onIdentChanged: firstTab()
    readonly property string puttingOf: form.startsWith("aside:") ? form.split(":")[3] : ident
    readonly property var puttingLeft: puttingOf === ident ? rest : Chats.find(puttingOf)?.left ?? null
    readonly property var putting: form.startsWith("aside:") ? [...puttingLeft?.lines ?? [], ...puttingLeft?.aside ?? []].filter(l => ["open", "parked"].includes(l.state)).find(l => String(l.id) === form.split(":")[1]) ?? null : null
    readonly property bool parks: form.split(":")[2] === "parked"
    onPuttingChanged: if (putting === null && form.startsWith("aside:")) form = ""
    function askAside(n, how, of = ident) {
        contentY = -topMargin;
        form = "aside:" + n + ":" + how + ":" + of;
    }
    // the line that is asked about
    readonly property var apart: form.startsWith("apart:") ? [...lines, ...parked].find(l => ["open", "parked"].includes(l.state) && l.check !== "waits" && String(l.id) === form.slice(6)) ?? null : null
    // nobody looks whether a line fits beside others while there are none
    readonly property bool apartFree: apart?.check === "free" || rest.alone === true
    readonly property var nextLine: Chats.next(chat)
    readonly property bool canStart: nextLine !== null || !(leads && lines.some(l => l.state === "started")) && rest.goal.some(g => !g.you && !g.apart && !g.waits)
    readonly property bool told: !!report.begun
    // what the owner still has to do, without what the agent checks now
    readonly property var steps: Chats.due(chat)
    function stepsText() {
        return steps.map(s => {
            const doubt = Tasks.doubt({ after_merging_doubt: s.doubt });
            const text = s.kind === "line" ? s.title + ": waits for " + s.text : s.kind === "point" ? "You looked at: " + s.text : (steps.length > 1 ? s.title + ": " : "") + Tasks.plain(s.text);
            return (doubt ? "Ask the agent before you do this. " + doubt + ", so it may be out of date:\n" : "") + text + (s.missing ? "\nThe agent looked. Still missing: " + s.missing : "");
        }).join("\n");
    }
    function did(what) {
        tellIt("Telling the agent", ["did", ident, ...what]);
    }
    function claimed(kind, of, text) {
        const c = (report.claims ?? []).filter(c => c.kind === kind && c.of === String(of)).pop();
        return c?.text === text ? c : null;
    }
    // the open points of the goal and lines of the list, by name
    readonly property var openNames: [...lines.map(l => l.text), ...parked.map(l => l.text + " (parked)"), ...rest.goal.map(g => goal.find(i => i.id === g.id)?.text ?? "")].filter(s => s)
    readonly property var detail: task ? Tasks.details[task.id] ?? null : null
    readonly property var files: detail?.files ?? []
    readonly property var loose: detail?.uncommitted ?? []
    readonly property var review: task?.review ?? null
    // what the agent did not answer and what it leaves to the owner first, then the newest
    readonly property var findings: (report.findings ?? []).slice().sort((a, b) => rank(a) - rank(b) || (a.answer ? 0 : b.must - a.must) || b.id - a.id)
    function rank(f) {
        return !f.answer ? 0 : f.answer === "owner" ? 1 : 2;
    }
    readonly property bool canReview: task !== null && detail?.pending === true && loose.length === 0 && ["done", "stopped", "tell it to go on", "your turn", "interrupted", "pull request", "ready to send", "approved", "in merge queue", "others wrote", "something is missing"].includes(state_)
    // who stands for a point of the goal
    function vouch(i) {
        const now = i.vouch ?? (i.done ? "agent" : "open");
        const how = {
            "proven": { tag: "PROVEN", tone: Theme.accent, fill: true, text: "Overdrive ran: " + i.run },
            "reviewer": { tag: "THE REVIEWER SAYS SO", tone: Theme.accent, text: i.judged?.text },
            "seen": { tag: "YOU CHECKED IT", tone: Theme.accent, fill: true, text: i.proof },
            "checking": { tag: "THE AGENT CHECKS IT", tone: Theme.accent, text: "You looked at: " + i.proof },
            "you": { tag: "YOU CHECK THIS", tone: Theme.head, text: "Look at: " + i.proof + (claimed("point", i.id, i.text)?.found === "missing" ? "\nThe agent looked. Still missing: " + claimed("point", i.id, i.text).say : "") },
            "agent": { tag: "THE AGENT SAYS SO", tone: Theme.warn, text: i.shown },
            "failed": { tag: "FAILED", tone: Theme.alert, text: "Overdrive ran: " + i.run + (i.passed?.text ? "\n" + i.passed.text : "") },
            "not met": { tag: "NOT MET", tone: Theme.alert, text: "The reviewer: " + (i.judged?.text ?? "") }
        }[now] ?? { tag: "OPEN", tone: Theme.dim, text: i.you ? "You will check: " + i.proof : "Proof: " + i.proof };
        if (i.parked && ["open", "failed", "not met", "you"].includes(now))
            return { tag: "PARKED", tone: Theme.muted, text: how.text, counts: false };
        if (i.later && ["open", "failed", "not met"].includes(now))
            return { tag: "PLANNED FOR LATER", tone: Theme.muted, text: how.text, counts: false };
        const counts = how.tag !== "OPEN" && !i.stale && !["you", "checking", "failed", "not met"].includes(now);
        return Object.assign(how, { counts: counts }, i.stale ? { tag: "BEFORE THE LAST CHANGE", tone: Theme.muted, fill: false } : {});
    }
    // its open pull request as Overdrive saw it last, and what that does not have yet
    readonly property bool inReview: (task?.pull_request ?? 0) > 0 && task.pull_request_state === "open"
    readonly property var hub: inReview ? task.github ?? null : null
    readonly property var update: inReview ? task.update ?? null : null
    // what is here and not sent on purpose
    readonly property string held: update?.held ? "\nThe newest " + (hub?.base || "main branch") + " was taken in here. That stays here, as sending it can cancel the approval or take it out of the queue." : ""
    readonly property var unsent: {
        const u = update, all = [];
        if (u?.commits?.length) all.push(many(u.commits.length, "commit").toLowerCase());
        if (u?.title) all.push("a new description");
        if (u?.replies?.length) all.push(u.replies.length === 1 ? "1 reply" : u.replies.length + " replies");
        if (u?.ask?.length && !all.length) all.push("a request for a review");
        return all;
    }
    readonly property bool sendable: task !== null && !inReview && detail?.pending === true && loose.length === 0 && !["working", "needs permission", "question", "goal suggested", "the lead looks first", "has its answer", "checks what you did", "being corrected", "in review", "merged", "pull request"].includes(state_)
    readonly property string own: Tasks.busy[Agents.page] ?? ""
    // of any of its tasks. While its agent works that shows beside it, as STOP has to stay
    readonly property string underway: Tasks.doing((chat?.tasks ?? []).map(id => Tasks.find(id)).find(t => t?.doing) ?? null)
    readonly property string busy: own || (working || state_ === "needs permission" ? "" : underway)
    onOwnChanged: if (own === "" && form === "send" && !Tasks.ended[Agents.page]?.bad) form = ""
    // "goal": reading what it suggests; "send": what goes to GitHub; "away": what goes with the work; "lead": whether it leads; "main": letting it into the main folder; "clean": its merged tasks
    property string form: ""
    property bool menu: false
    property bool showDropped: false

    loading: busy !== "" || task !== null && detail === null || chat?.slim === true || task?.slim === true
    toast: Tasks.ended[Agents.page]?.text ?? Chats.error
    toastBad: Tasks.ended[Agents.page]?.bad ?? true
    inForm: form !== "" || menu
    leaveText: "GO BACK"
    function leaveForm() {
        if (menu)
            menu = false;
        else
            form = "";
    }
    onWishChanged: if (wish === null) form = ""
    onApartChanged: if (apart === null && form.startsWith("apart:")) form = ""

    readonly property string moment: (task?.id ?? "") + (task?.state ?? "") + (task?.since ?? "")
    onMomentChanged: if (task) Tasks.inspect(task.id)
    Component.onCompleted: { firstTab(); Chats.load(); }
    readonly property string key: Agents.page
    property string opened: ""
    onKeyChanged: if (opened === "") opened = key
    Component.onDestruction: Tasks.set("ended", opened, null)
    // commits come without a signal
    Timer { interval: 10000; repeat: true; running: root.working && root.task !== null; onTriggered: Tasks.inspect(root.task.id) }

    function many(n, what) {
        return n + " " + what + (n === 1 ? "" : "S");
    }
    // the task at hand is read again and again, the others when something about them changes
    readonly property string others: tasks.filter(t => t.id !== task?.id).map(t => t.id + " " + t.state).join("\n")
    onOthersChanged: Tasks.measure(others.split("\n").map(l => l.split(" ")[0]).filter(id => id))
    // what a task changed
    function changed(t) {
        const now = t.id === task?.id && detail !== null, sum = key => files.reduce((n, f) => n + Math.max(0, f[key]), 0);
        const size = now ? { files: files.length, added: sum("added"), removed: sum("removed") } : Tasks.sizes[t.id];
        return [
            size?.files ? many(size.files, "FILE") + "   +" + size.added + "  −" + size.removed : now && !loose.length && !Tasks.merged(t) ? "NOTHING CHANGED YET" : "",
            now && loose.length ? many(loose.length, "FILE") + " NOT COMMITTED YET" : ""
        ].filter(s => s).join("   ·   ");
    }
    // the first paragraph, for the band
    function start(text) {
        return Tasks.plain(text ?? "").trim().split(/\n\s*\n/)[0];
    }
    function openTask(form) {
        Agents.form = form;
        Agents.page = "task:" + task.id;
    }

    titleRight: Component {
        Row {
            spacing: Tokens.s3
            Button { visible: !root.chat?.open; text: "OPEN CHAT"; onClicked: Chats.resume(root.ident) }
            Txt { visible: root.chat?.open === true; anchors.verticalCenter: parent.verticalCenter; rightPadding: Tokens.s3; role: "caption"; text: "CHAT IS OPEN IN A TERMINAL" }
            Button { text: "···"; primary: root.menu; onClicked: root.menu = !root.menu }
        }
    }

    // the work it is a part of
    readonly property var whole: Chats.parentOf(chat)
    Row {
        visible: root.whole !== null
        spacing: Tokens.s3
        Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: (root.chat?.name || "A separate agent").toUpperCase() + ". PART OF" }
        Go { text: Redact.mask((root.whole?.title ?? "").toUpperCase()); onClicked: Agents.page = "chat:" + root.whole.id }
    }

    // it holds the plan. Until its own task is merged it still builds
    readonly property bool leads: report.lead === true
    // something small that the owner asked it to build itself
    readonly property bool small: leads && unmerged.length > 0 && lines.some(l => l.small && !l.work && l.task === unmerged[0].id)
    readonly property bool boarded: leads && !!chat?.board
    // its unfinished task can go to another agent
    readonly property bool hands: unmerged.length > 0 && !chat?.away && (leads || !!report.got_from)
    readonly property var unstarted: lines.filter(l => l.state === "open")
    // the list as it was when the form opened
    property int runRev: 0
    Txt { visible: root.leads; role: "caption"; text: root.small ? "LEADS THIS WORK, AND BUILDS SOMETHING SMALL THAT YOU ASKED FOR" : root.unmerged.length ? "WILL LEAD THIS WORK WHEN ITS TASK IS MERGED" : "LEADS THIS WORK. SEPARATE AGENTS BUILD IT" + (root.report.paused ? ". YOU PAUSED NEW STARTS" : root.report.approved ? ", AND IT STARTS THEM" : "") }

    // ---- what is next
    readonly property var next: {
        const said = start(chat?.message), t = task;
        if (chat?.away)
            return { head: "PUT AWAY", text: "Its chat is closed. Open it to go on where you left it.", calm: true };
        if (chat?.quiet)
            return state_ === "in review" ? { head: "ITS REVIEWER IS QUIET", text: Tasks.silence(chat.quiet) + ". Look in its chat, or stop it. You can have the work reviewed again after that." }
                : { head: "QUIET, TAKE A LOOK", text: Tasks.silence(chat.quiet) + ". Look in its chat, or stop it." + (report.now ? "\nWhat it said last: " + report.now : "") };
        switch (state_) {
        case "working":
            return { head: "WORKING. NOTHING NEEDS YOU", text: report.now || "It has not said yet what it is doing.", calm: true };
        case "needs permission":
            return { head: "ASKS PERMISSION", text: "It wants to do something and asks you first. Answer in its chat." };
        case "goal suggested":
            return goal.length ? { head: "IT WANTS TO CHANGE THE GOAL", text: [wish?.why || "", report.asks ? "It also asks: " + report.asks : "", Chats.looked(chat)].filter(s => s).join("\n") } : { head: "IT SUGGESTS A GOAL", text: many(wish?.items?.length ?? 0, "point").toLowerCase() + ". Nothing is agreed until you accept it." + (report.asks ? "\nIt also asks: " + report.asks : "") + (Chats.looked(chat) ? "\n" + Chats.looked(chat) : "") };
        case "something is missing":
            return { head: "SOMETHING IS STILL MISSING", text: stepsText() };
        case "checks what you did":
            return { head: "THE AGENT CHECKS WHAT YOU DID", text: Chats.line(chat) + ".", calm: true };
        case "has its answer":
            return { head: "HAS ITS ANSWER", text: Chats.line(chat) + ".", calm: true };
        case "the lead looks first":
            return { head: "THE LEAD LOOKS AT THIS FIRST", text: Chats.line(chat) + "\nYou get it when the lead does not settle it, after " + (report.look?.seen ? 10 : 3) + " minutes at most. You can answer it now all the same.", calm: true };
        case "being corrected":
            return { head: "BEING CORRECTED", text: Chats.line(chat) + ". Nothing needs you until then.", calm: true };
        case "agent suggested":
            if (report.lead_why)
                return { head: "IT SUGGESTS TO LEAD THIS WORK", text: report.lead_why };
            return { head: "IT SUGGESTS ANOTHER AGENT", text: "For something that stands on its own. Read it below." };
        case "waits its turn":
            if (report.start && !report.first && whole?.report?.paused)
                return { head: "HELD BACK", text: whole.away ? "You paused new starts, and the lead is put away. Start it here, or open the lead's chat and let it go on." : "You paused new starts. It starts when you let the lead go on.", calm: true };
            return { head: "WAITS ITS TURN", text: (chat?.place === 1 ? "It is next in the queue. " : chat?.place ? "It is number " + chat.place + " in the queue. " : "") + "Enough others work now. It starts by itself when one is done.", calm: true };
        case "waits for its helpers":
            return { head: "ITS HELPERS ARE AT WORK", text: "There is news for it. It hears of it when they are done, as they would be cut off otherwise.", calm: true };
        case "a line needs your yes":
            return { head: "A LINE NEEDS YOUR YES", text: Chats.line(chat) + ". Read it on the board." + (report.paused ? "" : " The rest goes on meanwhile.") };
        case "waits for its agents":
            return { head: "OTHERS BUILD, IT LEADS", text: Chats.line(chat) + ". It hears of them by itself. Write in its chat when you want to know or change something.", calm: true };
        case "waits for the lead":
            return { head: report.objection ? "DISAGREES WITH THE LEAD" : "ASKED THE LEAD", text: (report.asks_lead ?? "") + "\nIt goes on by itself with the answer. " + (report.objection ? "If they still disagree then, you decide." : "The lead comes to you when that is yours to decide."), calm: true };
        case "the lead looks at it":
            return { head: "STOPPED, THE LEAD LOOKS", text: "It did not go on when Overdrive told it to. The lead helps it, or comes to you." + (said ? "\nWhat it said last: " + said : ""), calm: true };
        case "goes on soon":
            return { head: "GOES ON SOON", text: Chats.failure(chat) + ". It goes on by itself in a moment.", calm: true };
        case "waits for more news":
            return { head: "WAITS FOR MORE NEWS", text: "Others still work, and what it has to hear is not urgent. It hears all of it together, by " + Chats.until(chat) + ".", calm: true };
        case "waits for somebody else":
            return { head: "WAITS FOR SOMEBODY ELSE", text: "For a pull request that is not its own. It goes on by itself when that is merged or closed. See NOW.", calm: true };
        case "waits for the plan":
            return { head: "WAITS FOR THE PLAN", text: "The plan of this account is used up. It goes on by itself after " + Chats.until(chat) + ".", calm: true };
        case "question":
            return { head: "HAS A QUESTION", text: [report.asks || chat?.asks || "", Chats.looked(chat)].filter(s => s).join("\n") };
        case "done":
            if (ownIdle)
                return { head: "NOTHING HAD TO CHANGE", text: idle.title + ": " + start(idle.reason) + "\n" + Chats.count(chat) + "." + (steps.length ? "\nWhat you still have to do: " + stepsText() : "") };
            return { head: sendable ? "READY" : "DONE", text: report.finished || "" };
        case "in review":
            return { head: "A REVIEWER IS LOOKING", text: "It checks the work with fresh eyes. The agent then goes on with what it found.", calm: true };
        case "reviewed":
            return { head: "THE REVIEW IS THERE", text: chat?.open ? "The agent has not read it yet. Tell it in its chat to go on." : "The agent has not read it yet. Open its chat and tell it to go on." };
        case "next is open":
            if (leads && !canStart && steps.length)
                return { head: "MERGED. SOMETHING IS LEFT FOR YOU", text: stepsText() + (lines.some(l => l.state === "started") ? "\nOthers still build." : "") };
            return { head: told ? "TOLD, OPEN ITS CHAT" : nextLine ? (idle ? "NOTHING TO CHANGE. NEXT: " : Chats.merged(rest) ? "MERGED. NEXT: " : "NEXT: ") + Redact.mask(nextLine.text).toUpperCase() : canStart ? "MERGED, BUT THE GOAL IS NOT REACHED" : "MERGED. THE GOAL WAITS FOR YOUR LOOK",
                text: (idle ? idle.title + " needed no changes: " + start(idle.reason) + "\n" : "") + (told ? "The agent could not be reached. Open its chat and write \"go on\".\n" : nextLine?.why ? nextLine.why + "\n" : "") + Chats.count(chat) + "." + (steps.length ? "\nWhat you still have to do: " + stepsText() : "") };
        case "merged":
            return steps.length ? { head: "SOMETHING IS LEFT FOR YOU", text: stepsText() }
                : Chats.allDone(chat) ? { head: "ALL DONE", text: Chats.count(chat) + ".", calm: true }
                : Chats.restParked(chat) ? { head: "MERGED. THE REST IS PARKED", text: Chats.parkedLine(chat) + "\n" + Chats.count(chat) + ". Nothing needs you.", calm: true }
                : rest.rest === "person" ? { head: "MERGED. THE REST WAITS FOR SOMEBODY", text: Chats.count(chat) + ". See for whom under STILL TO DO.", calm: true }
                : rest.rest === "waits" ? { head: "MERGED. THE REST WAITS", text: Chats.count(chat) + ". See for what under STILL TO DO.", calm: true }
                : rest.rest === "building" ? { head: lines.some(l => l.waits?.length) ? "MERGED. THE REST WAITS FOR ANOTHER AGENT" : "MERGED. ANOTHER AGENT BUILDS THE REST", text: Chats.count(chat) + ". Its page is under STILL TO DO.", calm: true }
                : { head: "MERGED. NOTHING ELSE IS NOTED", text: "Say in its chat what is next, or leave it.", calm: true };
        case "pull request":
            return { head: "PULL REQUEST #" + (t?.pull_request ?? ""), text: hub?.automatic ? "It was told to merge already. GitHub does that by itself as soon as it may." : hub?.asked?.length ? "It waits for a review by " + hub.asked.join(" and ") + "." : hub?.ci === "running" ? "Its checks are running." : hub?.ci === "cut off" ? "A check was cut off, which says nothing about the code. You can run it again on GitHub." : "It waits for others.", calm: true };
        case "ready to send":
            if (update?.cleared?.length && unsent[0] === "a request for a review")
                return { head: "THE APPROVAL DOES NOT COUNT ANY MORE", text: "GitHub cleared the approval by " + update.cleared.join(" and ") + (hub?.asked?.length ? "." : ", and nobody is asked for a review.") + " You can ask again." };
            return { head: "READY TO SEND", text: (report.finished ? report.finished + "\n" : "") + "Not on GitHub yet: " + unsent.join(", ") + "." + (hub?.queue ? " It is in the merge queue now, and new commits take it out again." : "") };
        case "feedback":
            return { head: "NEWS FROM GITHUB", text: many(findings.filter(f => !f.answer && !f.held).length, "finding").toLowerCase() + (chat?.open ? ". Tell the agent in its chat to go on." : ". The agent has not started on it.") };
        case "others wrote":
            return { head: "SOMEBODY ELSE WROTE ON GITHUB", text: "They have no say in the project, so the agent did not get it. Decide under FINDINGS whether it should look." };
        case "news from github":
            return { head: "NEWS FROM GITHUB", text: "The agent is about to read it.", calm: true };
        case "approved":
            return { head: "APPROVED", text: (hub?.out ? "It left the merge queue. As far as Overdrive can see nothing is in the way, so you can put it in again on GitHub." : "Nothing is in the way as far as Overdrive can see. You can merge it on GitHub.") + held };
        case "in merge queue":
            return hub?.queue?.stuck ? { head: "STUCK IN THE MERGE QUEUE", text: "GitHub says that it cannot be merged as it is. Look at it there." }
                : { head: "IN THE MERGE QUEUE", text: "It is at place " + (hub?.queue?.place ?? "?") + ". GitHub merges it by itself, and Overdrive tells the agent if it is thrown out." + held, calm: true };
        case "pull request closed":
            return { head: "PULL REQUEST CLOSED", text: "It was closed without merging." };
        case "not started":
            return { head: "ITS TASK COULD NOT START", text: t?.problem || "It was cut off. Tell the agent to try again." };
        case "starting":
            return { head: "ITS TASK IS BEING SET UP", text: "A big project takes a minute or more.", calm: true };
        case "interrupted":
            return { head: "CUT OFF", text: "It was in the middle of something. Open its chat and tell it to go on." };
        case "stopped":
            if (report.asks_lead)
                return { head: "GOT NO ANSWER FROM THE LEAD", text: "It asked: " + report.asks_lead + "\nAnswer it in its chat, or tell the lead to." };
            if (leads)
                return { head: "THE LEAD STOPPED", text: (chat?.failed ? Chats.failure(chat) + ". " : "") + "The others finish what they are at, but nobody answers them. Open its chat and tell it to go on." + (said ? "\nWhat it said last: " + said : "") };
            return { head: "STOPPED, TAKE A LOOK", text: (chat?.failed ? Chats.failure(chat) + ". Open its chat and tell it to go on.\n" : "") + (said || (chat?.failed ? "" : "It stopped without saying why.")) };
        case "tell it to go on":
            return { head: "TELL IT TO GO ON", text: chat?.open ? "Its chat is open in a terminal, so it has not heard the latest yet. Write \"go on\" there." : "It has not heard the latest yet. Open its chat and write \"go on\"." };
        case "your turn":
            return { head: Chats.allDone(chat) && unmerged.length === 0 ? "ALL DONE" : Chats.restParked(chat) && unmerged.length === 0 ? "THE REST IS PARKED" : "YOUR TURN", text: Chats.restParked(chat) && unmerged.length === 0 ? Chats.parkedLine(chat) + (said ? "\n" + said : "") : said, calm: true };
        case "can't tell":
            return { head: "CAN'T TELL", text: "Claude Code did not say how it is doing.", calm: true };
        }
        return { head: "", text: "", calm: true };
    }

    Item {
        id: band
        readonly property color tone: root.next.calm ? Theme.accent : Theme.head
        visible: root.chat !== null && root.form === ""
        width: parent.width
        height: Tokens.s4 + Math.max(Tokens.px(66), says.y + says.height + Tokens.s5)
        Item {
            y: Tokens.s4
            width: parent.width
            height: parent.height - y
            Rectangle { anchors.fill: parent; color: Qt.alpha(band.tone, 0.08) }
            Rectangle { x: -Tokens.s4; width: parent.width + 2 * Tokens.s4; height: 1; color: Qt.alpha(band.tone, 0.45) }
            Rectangle { x: Tokens.px(60); y: 3; width: parent.width * 0.4; height: 1; color: Qt.alpha(band.tone, 0.2) }
            Rectangle { y: parent.height - 1; width: parent.width; height: 1; color: Qt.alpha(band.tone, 0.25) }
            Rectangle { y: -Tokens.s4; width: 1; height: parent.height + Tokens.s5; color: Qt.alpha(band.tone, 0.8) }
            Txt { id: headline; x: Tokens.s6; y: Tokens.s5; width: says.width; wrapMode: Text.Wrap; maximumLineCount: 3; elide: Text.ElideRight; role: "label"; font.pixelSize: Tokens.row; color: band.tone; text: root.next.head }
            Txt {
                id: says
                x: Tokens.s6
                y: Math.max(Tokens.px(34), headline.y + headline.height + Tokens.s2)
                width: parent.width - buttons.width - Tokens.px(48)
                wrapMode: Text.Wrap
                maximumLineCount: 7
                font.pixelSize: Tokens.row
                color: Theme.bright
                text: root.busy ? root.busy + "…" : [root.underway && root.underway + "…", Redact.mask(root.next.text)].filter(s => s).join("\n")
            }
            Row {
                id: buttons
                anchors.right: parent.right
                anchors.rightMargin: Tokens.s5
                anchors.verticalCenter: parent.verticalCenter
                visible: root.busy === ""
                spacing: Tokens.s4
                Button { visible: root.chat?.away === true && !root.chat.open; text: "OPEN CHAT"; primary: true; onClicked: Chats.resume(root.ident) }
                // what is next has to wait until the chat is there again
                Row {
                    visible: !root.chat?.away
                    spacing: Tokens.s4
                    Button { visible: root.working; text: "STOP"; confirm: true; onClicked: root.tellIt("Stopping it", ["stop", root.ident]) }
                    Button { visible: root.working && !!root.chat?.quiet && !root.chat.open; text: "OPEN CHAT"; primary: true; onClicked: Chats.resume(root.ident) }
                    Button { visible: root.state_ === "in review" && !!root.chat?.quiet; text: "STOP IT"; confirm: true; onClicked: Tasks.run(Agents.page, "Stopping the reviewer", ["review", "--stop", root.task.id]) }
                    Button { visible: root.state_ === "in review" && !!root.chat?.quiet; text: "ITS CHAT"; primary: true; onClicked: Tasks.reviewer(root.task.id) }
                    Button { visible: root.state_ === "goal suggested" || root.state_ === "the lead looks first" && root.wish !== null; text: "READ IT"; primary: root.state_ === "goal suggested"; onClicked: { root.contentY = -root.topMargin; root.form = "goal"; } }
                    Button { visible: root.state_ === "the lead looks first" && !!root.report.asks && !root.chat?.open; text: "ANSWER"; onClicked: Chats.resume(root.ident) }
                    Button {
                        visible: !root.chat?.open && ["needs permission", "question", "stopped", "interrupted", "not started", "reviewed", "tell it to go on", "pull request closed"].includes(root.state_)
                        text: ["needs permission", "question"].includes(root.state_) ? "ANSWER" : "OPEN CHAT"
                        primary: true
                        onClicked: Chats.resume(root.ident)
                    }
                    Button {
                        visible: root.sendable && root.state_ === "done"
                        text: root.task?.merge ? "LOOK AND MERGE" : root.task?.no_remote ? "LOOK AT IT" : "LOOK AND SEND"
                        primary: true
                        onClicked: root.openTask(root.task.merge ? "merge" : root.task.no_remote ? "" : "pr")
                    }
                    Button { visible: root.state_ === "ready to send"; text: "LOOK AND SEND"; primary: true; onClicked: { root.contentY = -root.topMargin; root.form = "send"; } }
                    Button { visible: root.state_ === "feedback" && !root.chat?.open; text: "LET IT WORK ON THAT"; primary: true; onClicked: root.tellIt("Telling the agent", ["go", root.ident]) }
                    Button { visible: ["waits its turn", "waits for the plan", "goes on soon", "waits for more news"].includes(root.state_) || root.state_ === "being corrected" && !!root.report.waits; text: "START IT NOW"; onClicked: root.tellIt("Starting it", ["go", root.ident, "--anyway"]) }
                    Button { visible: ["pull request", "approved", "in merge queue", "others wrote", "something is missing"].includes(root.state_); text: "OPEN ON GITHUB"; primary: root.state_ === "approved"; onClicked: Agents.web(root.task.account, root.task.url) }
                    Button { visible: root.state_ === "next is open" && root.told && !root.chat?.open; text: "OPEN CHAT"; primary: true; onClicked: Chats.resume(root.ident) }
                    Go { visible: root.state_ === "next is open" && root.cleanUp !== ""; anchors.verticalCenter: parent.verticalCenter; text: root.cleanUp; onClicked: root.askClean() }
                    Button { visible: root.state_ === "next is open" && root.canStart && !root.told; text: "START NEXT"; primary: true; onClicked: root.tellIt("Telling the agent", ["begin", root.ident, ...(root.nextLine ? [String(root.nextLine.id)] : [])]) }
                    Button { visible: root.steps.length > 0 && (["merged", "next is open", "something is missing"].includes(root.state_) || root.state_ === "done" && root.ownIdle); text: "I DID IT"; primary: root.state_ !== "next is open"; onClicked: root.did(["steps"]) }
                    Button { visible: root.state_ === "merged" && root.task !== null; text: root.cleanUp || "DONE WITH IT…"; onClicked: root.cleanUp ? root.askClean() : root.openTask("finish") }
                    Button { visible: root.state_ === "done" && (root.task === null || root.ownIdle); text: "PUT AWAY…"; onClicked: root.form = "away" }
                }
            }
        }
    }
    // one that builds a part of another work cannot lead
    readonly property bool mayLead: !leads && whole === null && !!chat && !chat.away
    function askLead() {
        contentY = -topMargin;
        form = "lead";
    }
    function tellIt(what, args) {
        form = "";
        Tasks.run(Agents.page, what, args, "work");
    }
    readonly property string cleanUp: cleanable.length === 0 ? "" : over.length === 1 ? "CLEAN UP…" : "CLEAN UP " + over.length + "…"
    function askClean() {
        contentY = -topMargin;
        form = "clean";
    }
    onOverChanged: if (over.length === 0 && form === "clean") form = ""
    function away(clean) {
        form = "";
        Tasks.run(Agents.page, "Putting it away", ["away", ...(clean ? ["--clean"] : []), ident], "chat");
    }

    // ---- the merged tasks, all at once
    SettingsSection {
        visible: root.form === "clean"
        sign: Theme.head
        title: root.over.length === 1 ? "CLEAN UP THIS TASK?" : "CLEAN UP " + root.over.length + " MERGED TASKS?"
        Repeater {
            model: root.form === "clean" ? root.over : []
            Txt { required property var modelData; width: parent.width; elide: Text.ElideRight; font.bold: true; text: Redact.mask(modelData.title) + (modelData.adopted ? "   (its folder was there before, so it stays)" : "") }
        }
        Repeater {
            model: [
                (root.over.length === 1 ? "Its folder and branch go" : "Their folders and branches go") + ", here and on the remote. The work itself is in " + (root.over[0]?.base ?? "the main branch"),
                root.over.length === 1 ? "It stays if something in it would be lost, and you hear why" : "One with something in it that would be lost stays, and you hear why. The others go all the same",
                ...(root.steps.length ? ["What you still have to do stays here until you say I DID IT"] : []),
                "The chat goes on" + (root.unmerged.length ? ", and " + root.unmerged.map(t => Redact.mask(t.title)).join(", ") + " is not touched" : "")
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; onClicked: root.form = "" }
            Button { text: root.over.length === 1 ? "CLEAN UP" : "CLEAN UP ALL " + root.over.length; primary: true; onClicked: root.tellIt("Cleaning up", ["clean", root.ident]) }
        }
    }

    // ---- the whole work, which is more than a task
    SettingsSection {
        visible: root.form === "away"
        sign: Theme.head
        title: root.openNames.length ? "PUT THIS WORK AWAY? IT IS NOT ALL DONE" : "PUT THIS WORK AWAY?"
        Txt { visible: root.openNames.length > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: "Still open:" }
        Repeater {
            model: root.form === "away" ? root.openNames : []
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; font.bold: true; text: "·  " + Redact.mask(modelData) }
        }
        Repeater {
            model: root.form !== "away" ? [] : [
                "Its chat is closed. To go on with it, open it again on the project's page, under PUT AWAY. Nothing you said is lost",
                ...(root.cleanable.length ? [(root.cleanable.length === 1 ? "A merged task still has its folder and branch" : root.cleanable.length + " merged tasks still have their folders and branches") + ". Cleaning up removes them, unless something in them would be lost"] : []),
                ...root.unmerged.map(t => Redact.mask(t.title) + " is not merged. It stays as it is, and you go on with it when you open the chat again" + (t.pull_request_state === "open" ? ". Its pull request stays open, but its agent does not react to news until then" : ""))
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; primary: true; onClicked: root.form = "" }
            Button { visible: root.cleanable.length > 0; text: "PUT AWAY AND CLEAN UP"; onClicked: root.away(true) }
            Button { text: root.cleanable.length ? "PUT AWAY, KEEP FOLDERS" : "PUT AWAY"; onClicked: root.away(false) }
        }
    }

    // ---- past the guard
    SettingsSection {
        visible: root.form === "main"
        sign: Theme.head
        title: "LET IT CHANGE THE MAIN FOLDER?"
        Repeater {
            model: root.form !== "main" ? [] : [
                "Its agent works in a copy of its own, and is kept out of " + (root.chat?.repo ?? "the main folder") + ", which you use too",
                "If you allow this, what it changes there counts at once. Nobody reviews it first, and there is no merge to undo",
                "It counts for this work only, until you take it back under NOW"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + Redact.mask(modelData) }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; primary: true; onClicked: root.form = "" }
            Button { text: "ALLOW IT"; onClicked: root.tellIt("Telling the agent", ["allow", root.ident]) }
        }
    }

    // ---- one that leads
    SettingsSection {
        visible: root.form === "lead" || root.form === "" && !!root.report.lead_why
        sign: Theme.head
        title: root.leads ? "LET IT BUILD AGAIN?" : "MAKE THIS AGENT A LEAD?"
        Txt { visible: !!root.report.lead_why; width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: "It says: " + Redact.mask(root.report.lead_why ?? "") }
        Repeater {
            model: root.leads ? [
                "It takes the lines of the list itself again, one after another. Chat, goal, list and decisions stay",
                "Separate agents that build something now go on with it. What they asked the lead comes to you"
            ] : [
                "You talk with it, and it keeps the plan. It changes no files of the project any more, unless you ask it in the chat to build something small",
                "Each line you start gets a new agent. They write to each other when they have to, and you see it here",
                "You accept goals and merge as before. You start each line, or let it do that once you agree with its plan. Chat, goal, list and decisions stay",
                ...(root.unmerged.length ? ["Its task, " + Redact.mask(root.unmerged[0].title) + ", is not merged. A fresh agent can take that over, or the lead finishes it first"] : []),
                "It uses more of your plan, as the lead reads what the others do. For small work one agent is enough"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: root.form === "lead"; text: "GO BACK"; onClicked: root.form = "" }
            Button { visible: !root.leads && root.unmerged.length > 0; text: "LEAD, AND HAND ITS TASK OVER"; primary: true; enabled: root.busy === ""; onClicked: root.tellIt("Telling the agent", ["promote", root.ident, "--hand"]) }
            Button { text: root.leads ? "LET IT BUILD" : root.unmerged.length ? "FINISH ITS TASK FIRST" : "MAKE IT A LEAD"; primary: root.leads || root.unmerged.length === 0; enabled: root.busy === ""; onClicked: root.tellIt("Telling the agent", ["promote", root.ident, ...(root.leads ? ["--off"] : [])]) }
            Button { visible: root.form === "" && !root.leads; text: "NO, THANKS"; enabled: root.busy === ""; onClicked: root.tellIt("Telling the agent", ["promote", root.ident, "--no"]) }
        }
    }

    // ---- its unfinished task goes to another agent
    SettingsSection {
        visible: root.form === "hand" && root.hands
        sign: Theme.head
        title: root.report.got_from ? "GIVE THIS TASK BACK TO THE LEAD?" : "HAND ITS TASK TO A FRESH AGENT?"
        Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; font.bold: true; text: Redact.mask(root.unmerged[0]?.title ?? "") }
        Repeater {
            model: root.form !== "hand" ? [] : [
                "It first brings the task to a quiet point: all committed, no review running, every finding answered. Then it writes down what the other one has to know",
                (root.report.got_from ? "The lead" : "A fresh agent") + " goes on in the same folder, on the same branch and pull request, with the findings, the answers and what is not sent yet",
                "In the same step this one cannot change the folder any more. Nothing is sent or merged by that",
                ...(root.report.got_from ? ["This agent is put away then. Until the task is merged, the lead builds and leads"] : ["You can have it given back later, on the new agent's page", "It uses some of your plan, as the new agent has to read its way in. What the lead does not write down can get lost, but it can be asked"])
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; onClicked: root.form = "" }
            Button { text: root.report.got_from ? "GIVE IT BACK" : "HAND IT OVER"; primary: true; enabled: root.busy === ""; onClicked: root.tellIt("Telling the agent", ["hand", root.ident]) }
        }
    }

    // ---- a lead that starts agents by itself
    SettingsSection {
        visible: root.form === "run" && root.leads
        sign: Theme.head
        title: "LET IT START AGENTS FOR THIS?"
        Txt { width: parent.width; wrapMode: Text.Wrap; color: root.goal.length ? Theme.muted : Theme.warn; text: root.goal.length ? "The goal:" : "There is no agreed goal. It can start the lines below, and every new one needs your yes." }
        Repeater {
            model: root.form === "run" ? root.goal : []
            Txt { required property var modelData; width: parent.width; wrapMode: Text.Wrap; font.bold: true; text: "·  " + Redact.mask(modelData.text) }
        }
        Txt { visible: root.unstarted.length > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "The list:" }
        Repeater {
            model: root.form === "run" ? root.unstarted : []
            Column {
                required property var modelData
                width: parent.width
                Txt { width: parent.width; wrapMode: Text.Wrap; font.bold: true; text: modelData.id + "  " + Redact.mask(modelData.text) }
                Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(modelData.why ?? "") }
            }
        }
        Repeater {
            model: root.form !== "run" ? [] : [
                "It starts an agent for a line as soon as the line can be built, without asking you. You see each start with its reason",
                "It may correct the list, and add what the goal needs. What goes beyond the goal needs your yes",
                "Overdrive refuses a start that has to wait, or that may change the same places as a running task",
                "You still accept goals, send and merge. PAUSE stops new starts at once"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; onClicked: root.form = "" }
            Button { text: "LET IT START THEM"; primary: true; enabled: root.busy === "" && !root.wish; onClicked: root.tellIt("Telling the lead", ["run", root.ident, "--shown=" + root.runRev]) }
        }
    }

    // ---- another answer than the lead gave
    SettingsSection {
        id: overrule
        readonly property var it: root.form.startsWith("overrule:") ? (root.report.settled ?? []).find(s => String(s.id) === root.form.slice(9)) ?? null : null
        visible: it !== null
        sign: Theme.head
        title: "WHAT DO YOU WANT INSTEAD?"
        onVisibleChanged: instead.text = ""
        function send() {
            if (instead.text.trim() !== "" && root.busy === "")
                root.tellIt("Telling the agent", ["overrule", root.ident, String(it.id), "--", instead.text.trim()]);
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; font.bold: true; text: Redact.mask(Tasks.plain(overrule.it?.question ?? "")) }
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "The lead answered: " + Redact.mask(Tasks.plain(overrule.it?.answer ?? "")) }
        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "·  The agent changes what it built on that, and the lead corrects the plan" }
        Field { id: instead; width: parent.width; secret: true; hint: "Your answer"; onAccepted: overrule.send() }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; onClicked: root.form = "" }
            Button { text: "TELL THEM"; primary: true; enabled: root.busy === "" && instead.text.trim() !== ""; onClicked: overrule.send() }
        }
    }

    // ---- leaving a line for now, or for good
    SettingsSection {
        id: putAside
        visible: root.putting !== null
        sign: Theme.head
        title: root.parks ? "PARK THIS TASK?" : "DROP THIS TASK?"
        onVisibleChanged: { why.text = ""; until.text = ""; }
        function send() {
            root.tellIt(root.parks ? "Parking it" : "Dropping it", ["aside", root.puttingOf, String(root.putting.id), root.parks ? "parked" : "dropped", ...(why.text.trim() ? ["--why=" + why.text.trim()] : []), ...(root.parks && until.text.trim() ? ["--until=" + until.text.trim()] : [])]);
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; font.bold: true; text: Redact.mask(root.putting?.text ?? "") }
        Repeater {
            model: root.putting === null ? [] : root.parks ? ["It stays in sight, and nobody starts it until you take it back", "It holds nothing up, and the page does not ask you for it"]
                : ["For what is not needed any more, or was a mistake", "It stays in sight, folded away, and you can take it back", ...(root.putting.goal?.length ? ["What only it covers of the goal is open again. The agent then suggests the goal without that, and you accept it"] : [])]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Field { id: why; width: parent.width; secret: true; hint: "Why? The agent reads it too. You can leave it empty"; onAccepted: putAside.send() }
        Field { id: until; visible: root.parks; width: parent.width; secret: true; hint: "When to look at it again? For example: after a week of use"; onAccepted: putAside.send() }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "GO BACK"; onClicked: root.form = "" }
            Button { text: root.parks ? "PARK IT" : "DROP IT"; primary: true; enabled: root.busy === ""; onClicked: putAside.send() }
        }
    }

    // ---- another agent, for a line of the list
    SettingsSection {
        visible: root.apart !== null
        sign: Theme.head
        title: "START AN AGENT FOR THIS?"
        Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; font.bold: true; text: Redact.mask(root.apart?.text ?? "") }
        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            color: root.apartFree ? Theme.fg : Theme.warn
            text: root.rest.alone ? "Nobody else builds for this work now." : root.apart?.check === "free" ? "The agent of this work looked, and it can be built at the same time: " + Redact.mask(root.apart.apart ?? "")
                : root.apart?.check === "old" ? "The agent looked at this before something was merged, decided or added, so it may not be true any more" + (root.apart.apart ? ". It said: " + Redact.mask(root.apart.apart) : "") + ". Have it look again first."
                : "Nobody has looked whether this builds on something that is not merged yet, or changes the same files as other work. Then one of the two may have to be done again. Have the agent look first."
        }
        Txt { visible: !!root.apart?.person; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: "It waits for " + Redact.mask(root.apart?.person ?? "") + " Its agent hears that, and may ask you for the answer." }
        Repeater {
            model: root.apart === null ? [] : [
                "It gets a chat, a task and a pull request of its own",
                "It gets the words of this line and what was decided in this work so far, and asks you when that is not enough",
                "It starts from the main branch. What this work has not merged yet is not in there",
                ...(root.rest.alone ? [] : ["Two agents use up your plan faster"])
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: root.apart !== null && root.apartFree; text: "START IT"; primary: true; enabled: root.busy === ""; onClicked: root.tellIt("Starting it", ["begin", root.ident, String(root.apart.id), "--separate"]) }
            Button { visible: !!root.apart && !root.apartFree; text: "HAVE IT CHECKED"; primary: true; enabled: root.busy === ""; onClicked: root.tellIt("Asking the agent", ["vet", root.ident, String(root.apart.id)]) }
            Button { visible: !!root.apart && !root.apartFree; text: "START IT ANYWAY"; danger: true; confirm: true; enabled: root.busy === ""; onClicked: root.tellIt("Starting it", ["begin", root.ident, String(root.apart.id), "--separate", "--anyway"]) }
            Button { text: "GO BACK"; onClicked: root.form = "" }
        }
    }

    // ---- another agent, when it suggests one
    Repeater {
        model: root.form === "" ? root.report.wants ?? [] : []
        SettingsSection {
            id: want
            required property var modelData
            sign: Theme.head
            title: root.leads ? "ANOTHER AGENT?" : "IT SUGGESTED ANOTHER AGENT"
            spacing: Tokens.s4
            Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; font.bold: true; text: Redact.mask(want.modelData.title) }
            Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(Tasks.plain(want.modelData.text)) }
            Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: root.leads ? "It gets exactly this text, a chat of its own and its own copy of the project, and starts from the main branch." : "Only a lead has agents that work beside it now. " + (root.mayLead ? "Make this one a lead to start it, or say no, and it does its list one by one." : "Say no, and it does its list one by one.") }
            Row {
                spacing: Tokens.s4
                Button { visible: !root.leads && root.mayLead; text: "MAKE IT A LEAD…"; onClicked: root.askLead() }
                Button { visible: root.leads; text: "START IT"; primary: true; enabled: root.busy === ""; onClicked: root.tellIt("Starting it", ["start", root.ident, "--shown=" + want.modelData.id]) }
                Button { text: "NO, THANKS"; enabled: root.busy === ""; onClicked: root.tellIt("Telling the agent", ["drop", root.ident, "--shown=" + want.modelData.id]) }
            }
        }
    }

    // ---- how it goes: what counts now, what reviewers and GitHub say, and what was settled on the way
    Tabs {
        visible: board.visible && root.tabNames.length > 1
        keys: true
        numbered: false
        labels: root.tabNames.map(t => ({ "now": "NOW", "review": "REVIEW" + (points.open ? " · " + points.open + " OPEN" : ""), "history": "HISTORY" })[t])
        current: root.tabNames.indexOf(root.shownTab)
        onPicked: i => root.tab = root.tabNames[i]
    }
    Item {
        id: board
        readonly property bool wide: width > Tokens.px(720)
        // a tab with nothing on the left gives the right all the width
        readonly property bool oneSided: root.shownTab === "history" || root.shownTab === "review" && root.findings.length === 0
        readonly property real side: wide && !oneSided ? Tokens.px(292) : width
        visible: root.chat !== null && root.form === ""
        width: parent.width
        height: wide ? Math.max(left.height, right.height) : left.height + right.height

        Column {
            id: left
            width: board.wide ? board.width - board.side - Tokens.px(28) : board.width

            SettingsSection {
                visible: root.shownTab === "now" && root.goal.length > 0
                title: "GOAL"
                spacing: Tokens.s2
                headerRight: Row {
                    spacing: Tokens.s4
                    Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.goal.filter(i => root.vouch(i).counts).length + " OF " + root.goal.length + " DONE" }
                    Go { visible: !root.chat?.open; text: "CHANGE"; onClicked: Chats.resume(root.ident) }
                }
                Repeater {
                    model: root.goal
                    Item {
                        id: item
                        required property var modelData
                        readonly property var how: root.vouch(modelData)
                        width: parent.width
                        height: itemText.height + itemHow.height + (looked.visible ? looked.height : 0) + Tokens.s4
                        Rectangle { y: Tokens.px(4); width: Tokens.px(11); height: width; color: item.how.fill ? Qt.alpha(item.how.tone, 0.6) : "transparent"; border.color: item.how.tone }
                        Column {
                            id: itemText
                            x: Tokens.px(24)
                            width: parent.width - x - tag.width - Tokens.s5
                            Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: Redact.mask(item.modelData.text) }
                        }
                        Txt { id: itemHow; x: itemText.x; y: itemText.height + Tokens.s1; width: parent.width - x; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(item.how.text ?? "") }
                        Txt { id: tag; anchors.right: parent.right; y: Tokens.px(3); role: "caption"; color: item.how.tag === "OPEN" ? Theme.muted : item.how.tone; text: item.how.tag }
                        Go { id: looked; visible: item.modelData.vouch === "you" || item.modelData.you === true && item.modelData.vouch === "not met" && root.unmerged.length === 0 || item.modelData.vouch === "seen" && item.modelData.stale === true; x: itemText.x; y: itemHow.y + itemHow.height; text: "I DID IT, IT IS RIGHT"; onClicked: root.did(["point", String(item.modelData.id)]) }
                    }
                }
            }
            SettingsSection {
                visible: root.shownTab === "now" && root.goal.length === 0
                title: "WHAT YOU ASKED FOR"
                Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: Redact.mask(root.chat?.asked ?? "") }
                Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: root.wish ? "A goal is suggested." : root.report.corrected && root.report.suggested ? "The goal it suggested is being corrected." : "There is no goal. Ask for one in the chat when you want to agree on what counts as done." }
            }
            SettingsSection {
                visible: root.shownTab === "now" && root.hands
                title: root.report.got_from ? "TAKEN OVER FROM THE LEAD" : "ITS OWN TASK"
                sign: root.report.hand_over ? Theme.warn : Theme.accent
                spacing: Tokens.s4
                headerRight: Go { visible: root.busy === ""; text: root.report.hand_over ? "KEEP IT THERE" : root.report.got_from ? "GIVE IT BACK…" : "HAND IT OVER…"; onClicked: { if (root.report.hand_over) { root.tellIt("Telling the agent", ["hand", root.ident, "--off"]); } else { root.contentY = -root.topMargin; root.form = "hand"; } } }
                Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: Redact.mask(root.unmerged[0]?.title ?? "") }
                Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: root.report.hand_over ? (root.report.got_from ? "You asked it to give this back. It does that at the next quiet point." : "You asked it to hand this over. It does that at the next quiet point.") : root.report.got_from ? "It goes on where the lead stopped." : root.small ? "You asked it to build this itself. Once it is merged, it only leads again. A fresh agent can go on with it." : "Until this is merged, it builds and leads. A fresh agent can go on with it." }
            }
            SettingsSection {
                id: starts
                property bool all: false
                readonly property var did: (root.report.changes ?? []).slice().reverse()
                readonly property bool on: root.report.approved === true
                readonly property int total: Agents.config?.together || 2
                visible: root.shownTab === "now" && root.boarded && !root.chat?.away
                title: !on ? "YOU START THE AGENTS" : root.report.paused ? "PAUSED" : "THE LEAD STARTS THE AGENTS"
                sign: root.report.paused ? Theme.warn : Theme.accent
                spacing: Tokens.s4
                headerRight: Row {
                    spacing: Tokens.s5
                    Go { visible: root.busy === "" && !starts.on && !root.wish; text: "LET IT START THEM…"; onClicked: { root.runRev = root.report.rev ?? 0; root.contentY = -root.topMargin; root.form = "run"; } }
                    Go { visible: root.busy === "" && starts.on; text: root.report.paused ? "LET IT GO ON" : "PAUSE"; onClicked: root.tellIt(root.report.paused ? "Telling the lead" : "Pausing", ["run", root.ident, ...(root.report.paused ? [] : ["--off"])]) }
                }
                Txt { visible: root.report.paused === true; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "Nobody new starts, also not those that wait in the line. Agents at work finish their task." }
                Row {
                    spacing: Tokens.s2
                    Txt { anchors.verticalCenter: parent.verticalCenter; rightPadding: Tokens.s3; role: "caption"; text: "AT WORK AT THE SAME TIME" }
                    Repeater {
                        model: Math.max(starts.total - 1, root.report.most ?? 0)
                        Button { required property int index; text: String(index + 1); primary: root.report.most === index + 1; enabled: root.busy === ""; onClicked: root.tellIt("Noting it", ["most", root.ident, String(index + 1)]) }
                    }
                    Button { text: "UP TO " + starts.total + ", AS FOR ALL"; primary: !root.report.most; enabled: root.busy === ""; onClicked: root.tellIt("Noting it", ["most", root.ident, "all"]) }
                }
                Repeater {
                    model: starts.all ? starts.did : starts.did.slice(0, 3)
                    Column {
                        id: step
                        required property var modelData
                        width: parent.width
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: step.modelData.what.toUpperCase() + "  " + (step.modelData.line ? step.modelData.line + "  " : "") + Redact.mask(step.modelData.text) }
                        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(step.modelData.why) + "  ·  " + Agents.ago(step.modelData.time) }
                        Txt { visible: !!step.modelData.was; width: parent.width; wrapMode: Text.Wrap; maximumLineCount: starts.all ? 20 : 2; elide: Text.ElideRight; color: Theme.muted; text: "Before: " + Redact.mask(step.modelData.was ?? "") }
                        Txt { visible: !!step.modelData.waits; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "It waited for " + Redact.mask(step.modelData.waited ?? "") + ", now for " + Redact.mask(step.modelData.waits ?? "") }
                        Txt { visible: text !== ""; role: "caption"; text: (step.modelData.goal ?? []).map(n => root.goal.findIndex(i => i.id === n) + 1).filter(n => n > 0).map(n => "FOR POINT " + n).join(", ") }
                    }
                }
                Go { visible: starts.did.length > 3; text: starts.all ? "SHOW FEWER" : "AND " + (starts.did.length - 3) + " MORE"; onClicked: starts.all = !starts.all }
            }
            SettingsSection {
                visible: root.shownTab === "now" && !root.chat?.away
                title: root.boarded ? "THE BOARD" : "STILL TO DO"
                spacing: Tokens.s4
                headerRight: Row {
                    spacing: Tokens.s5
                    Go { visible: root.mayLead && root.lines.filter(l => l.state === "open").length + (root.unmerged.length ? 1 : 0) > 1 && root.busy === ""; text: "MAKE IT A LEAD…"; onClicked: root.askLead() }
                    Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Chats.count(root.chat).split(". ")[0].toUpperCase() }
                }
                AgentBoard {
                    visible: root.boarded
                    rows: root.chat?.board ?? []
                    lines: [...root.lines, ...(root.rest.aside ?? [])]
                    goal: root.goal
                    still: root.busy !== "" || !!root.chat?.away
                    claims: root.report.claims ?? []
                    onDid: n => root.did(["line", String(n)])
                    onStart: n => { root.contentY = -root.topMargin; root.form = "apart:" + n; }
                    onCheck: n => root.tellIt("Asking the agent", ["vet", root.ident, String(n)])
                    onAside: (n, how, of) => root.askAside(n, how, of || root.ident)
                    onBack: (n, of) => root.tellIt("Putting it back", ["aside", of || root.ident, String(n), "back"])
                    onAgree: (n, rev) => root.tellIt("Telling the lead", ["agree", root.ident, String(n), "--shown=" + rev])
                }
                Repeater {
                    model: root.boarded ? [] : root.lines
                    Item {
                        id: line
                        required property var modelData
                        // the work of the separate agent that builds it
                        readonly property var claim: modelData.person ? root.claimed("line", modelData.id, modelData.person) : null
                        readonly property var builder: modelData.state === "started" && modelData.work ? Chats.find(modelData.work) : null
                        width: parent.width
                        height: lineText.height
                        Column {
                            id: lineText
                            width: parent.width
                            spacing: Tokens.s1
                            Txt { width: parent.width - lineEnd.width - Tokens.s5; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: Redact.mask(line.modelData.text) }
                            Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(line.modelData.why ?? "") }
                            Txt { visible: line.modelData.state === "started" && !line.modelData.work; width: parent.width; wrapMode: Text.Wrap; role: "caption"; color: root.chat?.needs_you ? Theme.head : Theme.accent; text: "THIS AGENT:  " + Chats.say(root.chat ?? ({})) }
                            Go { visible: line.builder !== null; tone: line.builder?.needs_you ? Theme.head : Theme.accent; text: (line.builder?.name || "Separate agent").toUpperCase() + ":  " + (line.builder ? line.builder.away ? "PUT AWAY" : Chats.say(line.builder) : "") + "   →"; onClicked: Agents.page = "chat:" + line.modelData.work }
                            Txt { visible: !!line.modelData.parts; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "May change: " + Redact.mask(line.modelData.parts ?? "") }
                            Txt { visible: line.modelData.check === "waits"; width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "AFTER: " + Redact.mask((line.modelData.waits ?? []).map(n => root.lines.find(l => l.id === n)?.text ?? (root.parked.find(l => l.id === n)?.text ?? "") + " (parked)").join(", ")) }
                            Txt { visible: !!line.modelData.person && line.modelData.state === "open"; width: parent.width; wrapMode: Text.Wrap; role: "caption"; color: Theme.warn; text: "WAITS FOR " + Redact.mask(line.modelData.person ?? "") }
                            Txt { visible: line.claim !== null; width: parent.width; wrapMode: Text.Wrap; color: line.claim?.found ? Theme.warn : Theme.accent; text: line.claim?.found ? "The agent looked. Still missing: " + Redact.mask(line.claim.say) : "You did it, and the agent checks" }
                            Txt { visible: line.modelData.check === "free"; role: "caption"; text: "CAN BE BUILT AT THE SAME TIME" }
                            Txt { visible: line.modelData.asked === true && line.modelData.state === "open" && (root.working || !!root.report.news?.length); role: "caption"; color: Theme.accent; text: "THE AGENT LOOKS WHETHER IT CAN BE BUILT AT THE SAME TIME" }
                            Txt { visible: !!line.modelData.goal?.length; role: "caption"; text: "FOR THE GOAL: " + (line.modelData.goal ?? []).map(n => root.goal.findIndex(i => i.id === n) + 1).filter(n => n > 0).map(n => "POINT " + n).join(", ") }
                        }
                        Row {
                            id: lineEnd
                            anchors.right: parent.right
                            spacing: Tokens.s4
                            Go { visible: line.modelData.check === "waits" && root.busy === "" && !root.chat?.away; text: "CHECK AGAIN"; onClicked: root.tellIt("Asking the agent", ["vet", root.ident, String(line.modelData.id)]) }
                            Go { visible: root.leads && line.modelData.state === "open" && line.modelData.check !== "waits" && root.busy === "" && root.report.begun?.line !== line.modelData.id && !root.chat?.away; text: "START…"; onClicked: { root.contentY = -root.topMargin; root.form = "apart:" + line.modelData.id; } }
                            Go { visible: line.modelData.state === "open" && !!line.modelData.person && root.busy === "" && !root.chat?.away && (line.claim === null || !!line.claim.found); text: "I DID IT"; onClicked: root.did(["line", String(line.modelData.id)]) }
                            Go { visible: line.modelData.state === "open" && root.busy === ""; text: "PARK…"; onClicked: root.askAside(line.modelData.id, "parked") }
                            Go { visible: line.modelData.state === "open" && root.busy === ""; text: "DROP…"; onClicked: root.askAside(line.modelData.id, "dropped") }
                            Go { visible: line.modelData.state !== "open" && root.busy === ""; text: "REMOVE"; onClicked: root.tellIt("Removing it", ["remove", root.ident, String(line.modelData.id)]) }
                        }
                    }
                }
                Txt { visible: !root.boarded && root.parked.length > 0; role: "caption"; font.bold: true; text: "PARKED, NOBODY STARTS THESE FOR NOW" }
                Repeater { model: root.boarded ? [] : root.parked; AsideLine {} }
                Go { visible: !root.boarded && root.dropped.length > 0; tone: Theme.muted; text: "DROPPED: " + root.dropped.length + (root.showDropped ? "   FOLD" : "   SHOW"); onClicked: root.showDropped = !root.showDropped }
                Repeater { model: !root.boarded && root.showDropped ? root.dropped : []; AsideLine {} }
                Txt { visible: !!root.chat?.left?.unlisted?.length; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: "The list is full. The agent also wanted to add: " + Redact.mask((root.chat?.left?.unlisted ?? []).join("; ")) + ". Drop or park a line to make room." }
                Txt { visible: root.boarded ? root.chat.board.length === 0 : root.lines.length + root.parked.length === 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "Nothing is planned after this. The agent notes here what comes later, and so can you." }
                Field {
                    id: add
                    width: parent.width
                    secret: true
                    hint: "Add a task for later, and press Enter"
                    onAccepted: text => {
                        const said = text.trim();
                        if (said === "" || root.busy !== "")
                            return;
                        Tasks.run(Agents.page, "Noting it", ["add", root.ident, "--", said], "work");
                        add.text = "";
                    }
                }
            }
            SettingsSection {
                id: jobs
                property bool all: false
                visible: root.shownTab === "now" && (root.tasks.length > 0 && (!root.boarded || root.over.length > 0))
                title: "TASKS"
                spacing: 0
                headerRight: Row {
                    spacing: Tokens.s5
                    Go { visible: root.cleanUp !== "" && root.busy === ""; text: root.cleanUp; onClicked: root.askClean() }
                    Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: String(root.tasks.length) }
                }
                Repeater { model: jobs.all ? root.tasks : root.tasks.slice(0, 5); TaskRow { note: root.changed(modelData) } }
                Go { visible: root.tasks.length > 5; text: jobs.all ? "SHOW FEWER" : "AND " + (root.tasks.length - 5) + " MORE"; onClicked: jobs.all = !jobs.all }
            }
            SettingsSection {
                id: points
                property bool all: false
                readonly property int open: root.findings.filter(f => root.rank(f) < 2).length
                // the answered ones fold away
                readonly property int first: Math.max(open, 2)
                visible: root.shownTab === "review" && root.findings.length > 0
                sign: open > 0 ? Theme.warn : Theme.accent
                title: "FINDINGS"
                spacing: Tokens.s4
                headerRight: Txt { role: "caption"; text: root.findings.length + "   " + (points.open ? points.open + " OPEN" : "ALL ANSWERED") }
                Repeater {
                    model: points.all ? root.findings : root.findings.slice(0, points.first)
                    Item {
                        id: point
                        required property var modelData
                        width: parent.width
                        height: said.height
                        Column {
                            id: said
                            width: parent.width - end.width - Tokens.s5
                            spacing: Tokens.s1
                            Txt { visible: !!point.modelData.github; role: "caption"; text: point.modelData.from === "GitHub" ? "ON GITHUB" + (point.modelData.where ? "   " + Redact.mask(point.modelData.where) : "") : Redact.mask(point.modelData.from.toUpperCase()) + ", ON GITHUB" + (point.modelData.where ? "   " + Redact.mask(point.modelData.where) : "") }
                            Txt { width: parent.width; wrapMode: Text.Wrap; maximumLineCount: point.modelData.held === true && !point.modelData.answer ? 1000000 : 6; elide: Text.ElideRight; text: Redact.mask(Tasks.plain(point.modelData.text)) }
                            Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: point.modelData.why ? (point.modelData.answer === "closed" ? "" : "The agent: ") + Redact.mask(point.modelData.why) : "" }
                            Row {
                                visible: point.modelData.held === true && !point.modelData.answer && root.busy === ""
                                spacing: Tokens.s5
                                Go { text: "LET THE AGENT LOOK"; onClicked: root.tellIt("Telling the agent", ["hear", root.ident, String(point.modelData.id), "--shown=" + point.modelData.time]) }
                                Go { text: "LEAVE IT"; onClicked: root.tellIt("Noting it", ["hear", root.ident, String(point.modelData.id), "--not"]) }
                            }
                        }
                        Txt {
                            id: end
                            anchors.right: parent.right
                            y: Tokens.px(2)
                            role: "caption"
                            color: root.rank(point.modelData) === 1 ? Theme.head : point.modelData.answer ? Theme.muted : point.modelData.must ? Theme.warn : Theme.fg
                            text: ({ "fixed": "FIXED", "disagreed": "DISAGREES", "owner": "YOU DECIDE", "closed": "GONE", "left": "LEFT ALONE" })[point.modelData.answer] ?? (point.modelData.held ? "HELD FOR YOU" : point.modelData.must ? "MUST FIX" : "MINOR")
                        }
                    }
                }
                Go { visible: root.findings.length > points.first; text: points.all ? "SHOW FEWER" : "AND " + (root.findings.length - points.first) + " MORE"; onClicked: points.all = !points.all }
            }
            SettingsSection {
                visible: root.shownTab === "now" && !!root.chat?.message && !root.working
                title: "WHAT IT SAID LAST"
                Txt {
                    id: message
                    property bool all: false
                    width: parent.width
                    wrapMode: Text.Wrap
                    maximumLineCount: all ? 1000 : 10
                    text: Redact.mask(Tasks.plain(root.chat?.message ?? ""))
                }
                Go { visible: message.truncated || message.all; text: message.all ? "SHOW LESS" : "SHOW ALL"; onClicked: message.all = !message.all }
            }
        }

        Column {
            id: right
            x: board.wide ? board.width - width : 0
            y: board.wide ? 0 : left.height
            width: board.side

            SettingsSection {
                visible: root.shownTab === "now"
                title: "NOW"
                spacing: Tokens.s2
                headerRight: Txt { role: "caption"; text: root.working && root.report.now_at ? Agents.ago(root.report.now_at) : root.working ? "" : "RESTING" }
                Txt { width: parent.width; wrapMode: Text.Wrap; text: root.working ? Redact.mask(root.report.now || "At work") : root.state_ === "in review" ? "Waits for the reviewer" : root.state_ === "waits for its helpers" ? "Waits for its helpers" : root.state_ === "the lead looks first" ? "Waits for the lead, or for you" : root.state_ === "waits for somebody else" ? "Waits for somebody else" : root.state_ === "waits for its agents" ? "Waits for its agents" : ["waits for the lead", "the lead looks at it"].includes(root.state_) ? "Waits for the lead" : root.state_.startsWith("waits") ? "Waits to start" : root.chat?.needs_you ? "Waits for you" : root.state_ === "pull request" ? "Waits for others" : "Nothing to do" }
                Txt { visible: text !== ""; role: "caption"; text: [Chats.runs(root.chat), AgentUsage.of(root.ident)].filter(s => s).join(" · ") }
                Go { visible: Chats.closable(root.chat); text: "CLOSE IT"; onClicked: Chats.close(root.chat) }
                Txt { visible: root.chat?.runs === "at rest"; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "That frees its memory. The chat stays, and goes on when you open it or something new comes. After an hour at rest it closes by itself." }
                Repeater {
                    model: root.working || root.state_ === "waits for its helpers" ? root.report.helpers ?? [] : []
                    Item {
                        required property var modelData
                        width: parent.width
                        height: Tokens.px(22)
                        Txt { width: parent.width - since.width - Tokens.s4; anchors.verticalCenter: parent.verticalCenter; text: "› Helper: " + modelData.kind }
                        Txt { id: since; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Agents.ago(modelData.since) }
                    }
                }
                Repeater {
                    model: root.report.awaits ?? []
                    Column {
                        id: awaited
                        required property var modelData
                        width: parent.width
                        topPadding: Tokens.s3
                        spacing: Tokens.s1
                        Txt { role: "caption"; text: "WAITS FOR #" + awaited.modelData.url.split("/").pop() }
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(awaited.modelData.title) }
                        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(awaited.modelData.why) }
                        Row {
                            spacing: Tokens.s4
                            Go { text: "OPEN IT"; onClicked: Agents.web(root.chat.account, awaited.modelData.url) }
                            Go { visible: root.busy === ""; text: "DO NOT WAIT"; onClicked: root.tellIt("Telling the agent", ["unwait", root.ident, awaited.modelData.url]) }
                        }
                    }
                }
                Repeater {
                    model: [...(root.unmerged.length ? Tasks.shared(root.detail) : []), ...Tasks.sharedBetween(root.report.same_files, root.unmerged[0]?.id ?? "")]
                    Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: modelData }
                }
                Txt { visible: root.report.main === true; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: "It may change the project's main folder" }
                Go { visible: root.report.main === true && root.busy === ""; text: "TAKE THAT BACK"; onClicked: root.tellIt("Noting it", ["allow", root.ident, "--off"]) }
            }
            SettingsSection {
                id: kin
                // the chat it came from, and separate agents that no line of the list shows. The work it is a part of stands at the top
                readonly property var them: [...(root.chat?.from && !root.whole ? [Chats.find(root.chat.from)] : []), ...Chats.works.filter(c => c.from === root.ident && !root.lines.some(l => l.work === c.id && l.state === "started"))].filter(c => c)
                visible: root.shownTab === "now" && them.length > 0 && !root.boarded
                title: "BELONGS WITH"
                spacing: Tokens.s2
                Repeater {
                    model: kin.them
                    Column {
                        required property var modelData
                        width: parent.width
                        Go { text: Redact.mask(parent.modelData.title); onClicked: Agents.page = "chat:" + parent.modelData.id }
                        Txt { width: parent.width; role: "caption"; text: parent.modelData.away ? "PUT AWAY" : Chats.say(parent.modelData) }
                    }
                }
            }
            SettingsSection {
                id: talk
                // newest first
                readonly property var them: (root.report.messages ?? []).slice().reverse()
                property bool all: false
                function name(id) {
                    const c = Chats.find(id);
                    return id === root.whole?.id ? "THE LEAD" : [c?.name, Redact.mask(c?.title ?? "an agent")].filter(s => s).join("  ").toUpperCase();
                }
                visible: root.shownTab === "history" && them.length > 0
                title: "BETWEEN THE AGENTS"
                spacing: Tokens.s4
                headerRight: Txt { role: "caption"; text: String(talk.them.length) }
                Repeater {
                    model: talk.all ? talk.them : talk.them.slice(0, 4)
                    Column {
                        id: wrote
                        required property var modelData
                        width: parent.width
                        spacing: Tokens.s1
                        Item {
                            width: parent.width
                            height: from.height
                            Txt { id: from; width: parent.width - sentAt.width - Tokens.s4; elide: Text.ElideRight; role: "caption"; color: Theme.accent; text: (wrote.modelData.mine ? "TO " : "FROM ") + talk.name(wrote.modelData.with) + (wrote.modelData.owner ? "   YOUR REQUEST" : "") }
                            Txt { id: sentAt; anchors.right: parent.right; role: "caption"; text: Agents.ago(wrote.modelData.time) }
                        }
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(Tasks.plain(wrote.modelData.text)) }
                    }
                }
                Go { visible: talk.them.length > 4; text: talk.all ? "SHOW FEWER" : "AND " + (talk.them.length - 4) + " MORE"; onClicked: talk.all = !talk.all }
            }
            SettingsSection {
                id: decided
                // newest first
                readonly property var them: (root.report.decisions ?? []).slice().reverse()
                property bool all: false
                visible: root.shownTab === "history" && them.length > 0
                title: "DECIDED WITHOUT YOU"
                spacing: Tokens.s4
                headerRight: Txt { role: "caption"; text: String(decided.them.length) }
                Repeater {
                    model: decided.all ? decided.them : decided.them.slice(0, 4)
                    Column {
                        required property var modelData
                        width: parent.width
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: Redact.mask(modelData.text) }
                        Txt { visible: !!modelData.why; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(modelData.why ?? "") }
                        Txt { visible: !!modelData.told?.length; width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "PASSED ON TO: " + Redact.mask((modelData.told ?? []).join(", ")) }
                    }
                }
                Go { visible: decided.them.length > 4; text: decided.all ? "SHOW FEWER" : "AND " + (decided.them.length - 4) + " MORE"; onClicked: decided.all = !decided.all }
            }
            SettingsSection {
                id: yours
                readonly property var them: (root.report.claims ?? []).slice(-4).reverse()
                readonly property bool shown: root.steps.length > 0 && !["merged", "next is open", "something is missing"].includes(root.state_) && !(root.state_ === "done" && root.ownIdle)
                visible: root.shownTab === "now" && (them.length > 0 || shown)
                title: "WHAT YOU DO"
                spacing: Tokens.s4
                Txt { visible: yours.shown; width: parent.width; wrapMode: Text.Wrap; text: "Left for you: " + Redact.mask(root.stepsText()) }
                Go { visible: yours.shown && root.busy === "" && !root.chat?.away; text: "I DID IT"; onClicked: root.did(["steps"]) }
                Repeater {
                    model: yours.them
                    Column {
                        id: mine
                        required property var modelData
                        width: parent.width
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: "You did: " + Redact.mask(mine.modelData.kind === "steps" ? "what was left after " + mine.modelData.title : mine.modelData.title) }
                        Txt { width: parent.width; wrapMode: Text.Wrap; color: mine.modelData.found === "missing" ? Theme.warn : Theme.muted; text: ({ "right": "The agent checked it: ", "theirs": "Your word counts: ", "missing": "Still missing then: " })[mine.modelData.found] ? ({ "right": "The agent checked it: ", "theirs": "Your word counts: ", "missing": "Still missing then: " })[mine.modelData.found] + Redact.mask(mine.modelData.say) : "The agent has not looked yet" }
                    }
                }
            }
            SettingsSection {
                id: settled
                // newest first
                readonly property var them: (root.report.settled ?? []).slice().reverse()
                property bool open: false
                visible: root.shownTab === "history" && them.length > 0
                title: "SETTLED BY THE LEAD"
                spacing: Tokens.s4
                headerRight: Txt { role: "caption"; text: String(settled.them.length) }
                Repeater {
                    model: settled.open ? settled.them : []
                    Column {
                        id: answered
                        required property var modelData
                        width: parent.width
                        spacing: Tokens.s1
                        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "It asked: " + Redact.mask(Tasks.plain(answered.modelData.question)) }
                        Txt { width: parent.width; wrapMode: Text.Wrap; text: "The lead answered: " + Redact.mask(Tasks.plain(answered.modelData.answer)) }
                        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "It goes by: " + Redact.mask(Tasks.plain(answered.modelData.from)) }
                        Txt { visible: !!answered.modelData.overruled; width: parent.width; wrapMode: Text.Wrap; color: Theme.accent; text: "You want instead: " + Redact.mask(answered.modelData.overruled ?? "") }
                        Go { visible: root.busy === "" && !root.chat?.away; text: answered.modelData.overruled ? "CHANGE THAT…" : "OVERRULE IT…"; onClicked: { root.contentY = -root.topMargin; root.form = "overrule:" + answered.modelData.id; } }
                    }
                }
                Go { text: settled.open ? "HIDE THEM" : "SHOW WHAT IT ANSWERED"; onClicked: settled.open = !settled.open }
            }
            SettingsSection {
                visible: root.shownTab === "review" && root.review !== null && root.state_ !== "in review"
                title: "LAST REVIEW"
                spacing: Tokens.s2
                headerRight: Go { text: "REVIEWER'S CHAT"; onClicked: Tasks.reviewer(root.task.id) }
                Txt { visible: ["not run", "failed"].includes(root.review?.tests?.state); width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: (root.review?.tests?.state === "failed" ? "Tests failed: " : "No tests ran: ") + Redact.mask(Tasks.plain(root.review?.tests?.text ?? "")) }
                Txt { width: parent.width; wrapMode: Text.Wrap; maximumLineCount: 5; text: Redact.mask(root.start(root.review?.message) || (root.review?.clean ? "It found nothing to report." : "It stopped before it was done.")) }
                Txt { visible: root.review?.stale === true; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "The code changed after it" }
                Repeater {
                    model: root.review?.unchecked ?? []
                    Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "Could not check: " + Redact.mask(Tasks.plain(modelData)) }
                }
            }
            SettingsSection {
                visible: root.shownTab === "review" && root.hub !== null
                sign: root.hub?.clash || root.hub?.ci === "failed" || root.hub?.review === "changes requested" ? Theme.warn : Theme.accent
                title: "ON GITHUB"
                spacing: Tokens.s2
                headerRight: Go { text: Tasks.looking ? "LOOKING…" : "LOOK NOW"; onClicked: Tasks.inspect(root.task.id, true) }
                Fact { name: "REVIEW"; text: root.hub?.review === "approved" ? "Approved" : root.hub?.review === "changes requested" ? "Changes requested" : root.hub?.by?.some(o => o.state === "cleared") ? "Approval cleared" : root.hub?.by?.some(o => o.state === "approved before") ? "Approved before the last push" : root.hub?.by?.length ? "Commented" : "None yet"; warns: root.hub?.review === "changes requested" || !root.hub?.review && root.hub?.by?.some(o => o.state === "cleared") === true }
                Fact { visible: !!root.hub?.asked?.length; name: "WAITS FOR"; text: Redact.mask((root.hub?.asked ?? []).join(", ")) }
                Fact { name: "CHECKS"; text: ({ "passed": "Passed", "failed": (root.hub?.checks ?? []).filter(c => ["failed", "timed out"].includes(c.state)).length + " failed", "running": "Running", "waiting": "Wait for somebody", "cut off": "Cut off, not failed" })[root.hub?.ci] ?? "None"; warns: ["failed", "cut off"].includes(root.hub?.ci) }
                Repeater {
                    model: (root.hub?.checks ?? []).filter(c => ["failed", "timed out", "lost", "cancelled"].includes(c.state) || c.again && c.state === "running").slice(0, 5)
                    Column {
                        id: check
                        required property var modelData
                        width: parent.width
                        bottomPadding: Tokens.s3
                        Go { width: parent.width; text: Redact.mask(check.modelData.name); onClicked: Agents.web(root.task.account, check.modelData.url) }
                        Txt {
                            width: parent.width
                            wrapMode: Text.Wrap
                            maximumLineCount: 6
                            elide: Text.ElideRight
                            color: Theme.muted
                            text: check.modelData.state === "running" ? "Runs again" : Redact.mask(check.modelData.why || "Overdrive could not find out why") + (check.modelData.told && !check.modelData.sure ? ". Not certain" : "") + (check.modelData.main ? "\nIt fails on " + (root.hub?.base ?? "main") + " too" : "")
                        }
                    }
                }
                Fact { visible: root.hub?.clash === true; name: "MERGE"; text: "Clashes with " + (root.task?.base ?? ""); warns: true }
                Fact { visible: root.hub?.draft === true; name: "STATE"; text: "Draft" }
                Fact { visible: !!(root.hub?.queue || root.hub?.out || root.hub?.automatic); name: "QUEUE"; text: root.hub?.queue ? root.hub.queue.stuck ? "In it, but GitHub cannot merge it so" : "At place " + root.hub.queue.place : root.hub?.automatic ? "Merges by itself when it may" : "Taken out" + (root.hub?.out?.why ? ": " + Redact.mask(root.hub.out.why) : ""); warns: !!(root.hub?.out || root.hub?.queue?.stuck) }
                Fact { visible: root.unsent.length > 0; name: "ONLY HERE"; text: root.unsent.join(", "); warns: true }
                Txt { visible: (root.report.skipped ?? 0) > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: root.report.skipped === 1 ? "One earlier comment counts as answered, as you wrote after it" : root.report.skipped + " earlier comments count as answered, as you wrote after them" }
                Txt { role: "caption"; text: root.hub ? "LAST LOOK: " + Agents.ago(root.hub.read) : "" }
            }
        }
    }

    // ---- what goes to GitHub
    AgentUpdate {
        visible: root.form === "send"
        task: root.task
        busy: root.busy
        unproven: root.goal.some(i => i.vouch === "failed" && !i.later)
        onBack: root.form = ""
        onTalk: { root.form = ""; Chats.resume(root.ident); }
        onSend: args => Tasks.run(Agents.page, "Sending it", ["pr", root.task.id, ...args])
    }

    // ---- agreeing on the goal
    readonly property bool first: goal.length === 0
    readonly property var agreed: goal.reduce((m, i) => Object.assign(m, { [i.id]: i }), {})
    // what the suggestion changes: { kind, old, item }
    readonly property var diff: {
        const all = (wish?.items ?? []).map(i => {
            const old = agreed[i.id] ?? null;
            return { kind: !old ? "NEW" : old.text === i.text && old.proof === i.proof && (old.run ?? "") === (i.run ?? "") && !!old.you === !!i.you ? "" : "CHANGED", old: old, item: i };
        });
        return all.concat(goal.filter(o => !(wish?.items ?? []).some(i => i.id === o.id)).map(o => ({ kind: "DROPPED", old: o, item: null })));
    }
    readonly property var kept: diff.filter(d => d.kind === "")
    readonly property var lost: diff.filter(d => d.kind !== "" && d.old?.done)

    SettingsSection {
        visible: root.form === "goal"
        sign: Theme.head
        title: root.first ? "THE AGENT SUGGESTS THIS GOAL" : "THE AGENT SUGGESTS A CHANGE"
        spacing: Tokens.s4
        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; text: Redact.mask(root.wish?.why ?? "") }
        Txt { visible: !!root.report.asks; width: parent.width; wrapMode: Text.Wrap; color: Theme.warn; text: "It also asks: " + Redact.mask(root.report.asks ?? "") + " Answer that in the chat." }
        Txt { visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.accent; text: Redact.mask(Chats.looked(root.chat)) }
        Repeater {
            model: root.form === "goal" ? root.diff.filter(d => d.kind !== "") : []
            Column {
                id: change
                required property var modelData
                width: parent.width
                spacing: Tokens.s1
                Term { visible: change.modelData.old !== null; item: change.modelData.old; tone: Theme.muted; name: change.modelData.kind === "DROPPED" ? "DROPPED" : "AGREED" }
                Term { visible: change.modelData.item !== null; item: change.modelData.item; tone: Theme.accent; name: root.first ? "" : "NEW" }
            }
        }
    }
    SettingsSection {
        visible: root.form === "goal" && !root.first
        title: "WHAT IT MEANS"
        spacing: Tokens.s2
        Repeater {
            model: [
                ...(root.lost.length ? [root.many(root.lost.length, "point").toLowerCase() + " that counted as done " + (root.lost.length === 1 ? "has" : "have") + " to be shown again, or " + (root.lost.length === 1 ? "goes" : "go")] : []),
                root.kept.length ? root.many(root.kept.length, "point").toLowerCase() + (root.kept.length === 1 ? " stays as it is" : " stay as they are") : "Nothing of the agreed goal stays as it is",
                "The agreed goal counts until you accept this one"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }
    SettingsSection {
        id: past
        readonly property var them: (root.report.history ?? []).slice(1).reverse()
        visible: root.form === "goal" && them.length > 0
        sign: Theme.muted
        title: "CHANGED BEFORE"
        spacing: Tokens.s2
        Repeater {
            model: past.them
            Item {
                required property var modelData
                width: parent.width
                height: because.height
                Txt { id: because; width: parent.width - when.width - Tokens.s5; wrapMode: Text.Wrap; text: Redact.mask(modelData.why ?? "") }
                Txt { id: when; anchors.right: parent.right; role: "caption"; text: Agents.ago(modelData.time) }
            }
        }
    }
    Column {
        visible: root.form === "goal"
        width: parent.width
        topPadding: Tokens.s4
        spacing: Tokens.s5
        Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "To change something, say it in the chat. The agent then suggests it again." }
        Flow {
            width: parent.width
            spacing: Tokens.s4
            Button { text: root.first ? "ACCEPT THIS GOAL" : "ACCEPT THE NEW GOAL"; primary: true; onClicked: root.tellIt("Telling the agent", ["accept", root.ident, "--shown=" + root.wish.id]) }
            Button { visible: !root.chat?.open; text: "TALK ABOUT IT"; onClicked: Chats.resume(root.ident) }
            Button { text: root.first ? "NO GOAL, JUST DO IT" : "KEEP IT AS AGREED"; onClicked: root.tellIt("Telling the agent", ["keep", root.ident, "--shown=" + root.wish.id]) }
            Button { text: "GO BACK"; onClicked: root.form = "" }
        }
    }

    // ---- rare actions
    MouseArea { parent: root; z: 4; visible: root.menu; anchors.fill: parent; onClicked: root.menu = false }
    Item {
        parent: root
        z: 5
        visible: root.menu
        anchors.right: parent.right
        anchors.rightMargin: Tokens.s6
        width: Tokens.px(246)
        height: rows.height + 2 * Tokens.s5
        Chamfer { anchors.fill: parent; topRight: 0; bottomLeft: 10; fill: Theme.bg; stroke: Theme.accent }
        Column {
            id: rows
            x: Tokens.s6
            y: Tokens.s5
            width: parent.width - 2 * x
            readonly property string at: root.task?.worktree ?? root.chat?.repo ?? ""
            Entry { text: "Open a terminal there"; onPicked: Projects.terminal(Agents.project(rows.at), Config.agentTerminal) }
            Entry { text: "Open in the editor"; onPicked: Projects.edit(Agents.project(rows.at), Config.agentTerminal) }
            Entry { shown: !!root.task?.url; text: "Open on GitHub"; onPicked: Agents.web(root.task.account, root.task.url) }
            Entry { shown: root.canReview; text: root.review ? "Have it reviewed again" : "Have it reviewed"; onPicked: Tasks.run(Agents.page, "Starting a reviewer", ["review", root.task.id]) }
            Entry { shown: root.task !== null; text: "Show its task"; onPicked: root.openTask("") }
            Entry { shown: !root.chat?.away && root.whole === null; text: root.leads ? "Let it build again…" : "Make it a lead, others build…"; onPicked: root.askLead() }
            Entry { shown: !root.chat?.away && !root.leads && root.report.main !== true; text: "Let it change the main folder…"; onPicked: { root.contentY = -root.topMargin; root.form = "main"; } }
            Rectangle { width: parent.width; height: 1; color: Theme.line }
            Entry { shown: !root.chat?.away && !root.working && root.state_ !== "needs permission"; text: "Put the work away…"; onPicked: { root.contentY = -root.topMargin; root.form = "away"; } }
            Entry { shown: root.unmerged.length > 0 && !root.working; text: "Discard its task…"; tone: Theme.alert; onPicked: root.openTask("discard") }
        }
    }

    // a parked or dropped line of the list
    component AsideLine: Item {
        id: asideLine
        required property var modelData
        width: parent.width
        height: asideWords.height
        Column {
            id: asideWords
            width: parent.width - asideEnd.width - Tokens.s5
            spacing: Tokens.s1
            Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.row; color: Theme.muted; text: Redact.mask(asideLine.modelData.text) }
            Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask(Chats.asideText(asideLine.modelData)) }
        }
        Row {
            id: asideEnd
            anchors.right: parent.right
            spacing: Tokens.s4
            Go { visible: asideLine.modelData.state === "parked" && root.busy === "" && !root.told && root.unmerged.length === 0 && !root.working && !root.chat?.away; text: "START IT"; onClicked: root.tellIt("Telling the agent", ["begin", root.ident, String(asideLine.modelData.id)]) }
            Go { visible: root.busy === ""; text: "TAKE IT BACK"; onClicked: root.tellIt("Putting it back", ["aside", root.ident, String(asideLine.modelData.id), "back"]) }
            Go { visible: root.busy === "" && asideLine.modelData.state === "parked"; text: "DROP…"; onClicked: root.askAside(asideLine.modelData.id, "dropped") }
        }
    }
    component Entry: ListRow {
        id: entry
        property string text
        property bool shown: true
        property color tone: Theme.fg
        signal picked
        visible: shown
        width: parent.width
        height: Tokens.px(29)
        navigable: true
        onClicked: {
            root.menu = false;
            picked();
        }
        Txt { anchors.verticalCenter: parent.verticalCenter; font.pixelSize: Tokens.row; text: entry.text; color: entry.hovered ? Theme.bright : entry.tone }
    }
    component Fact: Item {
        property string name
        property string text
        property bool warns: false
        width: parent.width
        height: Math.max(Tokens.px(20), value.height)
        Txt { role: "caption"; y: Tokens.px(2); text: parent.name }
        Txt { id: value; x: Tokens.px(92); width: parent.width - x; horizontalAlignment: Text.AlignRight; wrapMode: Text.Wrap; color: parent.warns ? Theme.warn : Theme.fg; text: parent.text }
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
    component Term: Item {
        id: term
        property var item: null
        property string name: ""
        property color tone: Theme.accent
        width: parent.width
        height: visible ? words.height + 2 * Tokens.s4 : 0
        Rectangle { anchors.fill: parent; color: Qt.alpha(term.tone, 0.07) }
        Rectangle { width: 1; height: parent.height; color: term.tone }
        Txt { x: Tokens.s6; y: Tokens.s4; role: "label"; color: term.tone; text: (term.item?.id ?? "") + (term.name ? "   " + term.name : "") }
        Column {
            id: words
            x: Tokens.px(term.name ? 120 : 44)
            y: Tokens.s4
            width: parent.width - x - Tokens.s6
            spacing: Tokens.s1
            Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: Tokens.lead; color: term.tone === Theme.accent ? Theme.bright : Theme.muted; text: Redact.mask(term.item?.text ?? "") }
            Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: Redact.mask((term.item?.you ? "You check: " : "Proof: ") + (term.item?.proof ?? "")) }
            Txt { visible: !!term.item?.run; width: parent.width; wrapMode: Text.Wrap; font.family: Theme.mono; font.pixelSize: Tokens.small; color: Theme.muted; text: "Overdrive runs: " + Redact.mask(term.item?.run ?? "") }
        }
    }
}
