pragma Singleton
// Pending updates, from the status `overdrive update --check` caches: the Arch lane (repo, AUR,
// news, kernel) and the Overdrive lane (the checkout and extensions). Updates run through
// overdrive, so the AUR trust list and the news check apply (ADR 0006, 0020).
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int repo: 0
    property int aur: 0
    property int news: 0
    property bool kernel: false
    property bool overdrive: false
    property int extensions: 0
    property bool stale: false
    property string checked: ""
    // [{ name, from, to, aur }]
    property var packages: []
    // why the machine needs a reboot, from `overdrive status`; empty when it does not
    property var reboot: []

    readonly property int system: repo + aur
    readonly property int total: system + (overdrive ? 1 : 0) + extensions

    // an update is changing the system: no second one, and no restart, until it ends
    readonly property bool running: progress !== null || runActive && runKind === "apply"

    function run(script) {
        if (running) {
            Quickshell.execDetached(["notify-send", "-a", "overdrive", "--", "An update is already running", "Its progress is in the Overdrive window, under UPDATES."]);
            return;
        }
        Jobs.terminal(["sh", "-c", script + "; overdrive update --check >/dev/null; printf '\\npress enter to close'; read -r _"]);
    }

    function updateSystem() {
        run("overdrive update --system");
    }

    function updateOverdrive() {
        run("overdrive update");
    }

    // the bar's button: whichever lanes have something pending, the Arch lane first
    function update() {
        const lanes = [];
        if (system > 0 || news > 0)
            lanes.push("overdrive update --system");
        if (overdrive || extensions > 0)
            lanes.push("overdrive update");
        if (lanes.length > 0)
            run(lanes.join(" && "));
    }

    readonly property string home: Quickshell.env("HOME")
    readonly property string runtime: Quickshell.env("XDG_RUNTIME_DIR")

    // The Overdrive lane run from the Overdrive window. A transient user unit, so closing the window or
    // restarting the shell never stops an install halfway; the shell only follows its log. The log's
    // first line names the run (review or apply), its last says how it ended; -1 is interrupted.
    // Apply first repeats the review's dry run and stops if anything differs from what was shown.
    readonly property string runLog: runtime + "/overdrive/update-ui.log"
    readonly property string reviewLog: runtime + "/overdrive/update-ui.review"
    property string runKind: ""
    property bool runActive: false
    property int runExit: 0
    property var runLines: []
    readonly property bool runNeedsTerminal: !runActive && runExit !== 0 && runLines.some(l => l.indexOf("in a terminal") >= 0)

    function runLane(kind) {
        if (running || runActive || startP.running)
            return;
        const review = "overdrive --no-color update --dry-run >\"$2\" 2>&1; c=$?; cat \"$2\"";
        const apply = "overdrive --no-color update --dry-run >\"$2.now\" 2>&1; if cmp -s \"$2\" \"$2.now\"; then overdrive --no-color update --yes; c=$?; "
            + "overdrive update --check >/dev/null 2>&1; else echo 'Something changed since the review; review again before applying.'; c=9; fi; rm -f \"$2.now\"";
        startP.command = ["systemd-run", "--user", "--quiet", "--collect", "--unit=overdrive-update-ui", "--expand-environment=no", "sh", "-c",
            "mkdir -p \"${1%/*}\" && exec >\"$1\" 2>&1; echo '== " + kind + "'; " + (kind === "apply" ? apply : review) + "; echo \"== exit $c\"", "sh", runLog, reviewLog];
        startKind = kind;
        startP.running = true;
    }

    property string startKind: ""

    Process {
        id: startP
        stderr: StdioCollector {
            onStreamFinished: if (text.trim() !== "") {
                root.runKind = root.startKind;
                root.runActive = false;
                root.runExit = -1;
                root.runLines = ["could not start: " + text.trim()];
            }
        }
    }

    // a run whose unit or process died says so, rather than running forever
    Timer {
        interval: 5000
        running: root.runActive || root.progress !== null
        repeat: true
        triggeredOnStart: true
        onTriggered: if (!aliveP.running) {
            aliveP.pid = root.progress ? root.progress.pid : 0;
            // pacman outlives a stopped update until the package at hand is done
            aliveP.command = ["sh", "-c", "systemctl --user is-active -q overdrive-update-ui; echo $?; test -d /proc/" + aliveP.pid + " || pgrep -x pacman >/dev/null; echo $?"];
            aliveP.running = true;
        }
    }

    Process {
        id: aliveP
        property int pid: 0
        stdout: StdioCollector {
            onStreamFinished: {
                const [unit, alive] = text.trim().split("\n");
                if (unit !== "0" && root.runActive) {
                    root.runActive = false;
                    root.runExit = -1;
                }
                // not a run that started meanwhile
                if (alive !== "0" && root.progress && root.progress.pid === aliveP.pid)
                    root.progress = null;
            }
        }
    }

    FileView {
        path: root.runLog
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            const lines = text().split("\n").filter(l => l !== "").map(l => l.split(root.home).join("~"));
            const head = lines.length > 0 && lines[0].startsWith("== ") ? lines[0].slice(3) : "";
            const tail = lines.length > 1 ? lines[lines.length - 1] : "";
            const done = tail.startsWith("== exit ");
            root.runKind = head;
            root.runActive = head !== "" && !done;
            root.runExit = done ? parseInt(tail.slice(8)) : 0;
            const body = lines.slice(head ? 1 : 0, done ? -1 : undefined);
            root.runLines = body.length > 300 ? body.slice(body.length - 300) : body;
        }
    }

    // the run in progress, either lane, from $XDG_RUNTIME_DIR/overdrive/update.json; null when none
    property var progress: null

    FileView {
        path: root.runtime + "/overdrive/update.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            try {
                const p = JSON.parse(text());
                root.progress = p.result === null ? p : null;
            } catch (e) {
                root.progress = null;
            }
        }
    }

    // past runs from the journal, newest first: { lane, kind, started, ended, result, pre, post, changed }
    property var history: []

    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || root.home + "/.local/state") + "/overdrive/updates.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            let j;
            try {
                j = JSON.parse(text());
            } catch (e) {
                return;
            }
            // the Arch lane records pacman -Q before and after; the Overdrive lane the package files it built
            root.history = (j.runs || []).slice(-20).reverse().map(r => {
                const before = new Set(r.packages_before || []);
                const changed = r.packages_before ? (r.packages_after || []).filter(l => !before.has(l)) : (r.builds || []).map(b => b.split("/").pop().replace(/-x86_64\.pkg\.tar\.zst$|-any\.pkg\.tar\.zst$/, ""));
                return { lane: r.lane, kind: r.kind, started: r.started, ended: r.ended || "", result: r.result || "", pre: r.pre_snapshot || 0, post: r.post_snapshot || 0,
                    built: !r.packages_before, changed: changed };
            });
        }
    }

    function checkReboot() {
        if (!rebootP.running)
            rebootP.running = true;
    }

    Process {
        id: rebootP
        command: ["overdrive", "--json", "status"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    root.reboot = JSON.parse(text).data.reboot || [];
                } catch (e) {}
            }
        }
    }

    // a terminal run ends with `update --check`, which rewrites the cache and so rechecks this too
    Timer {
        interval: 10 * 60 * 1000
        running: true
        repeat: true
        triggeredOnStart: true
        onTriggered: root.checkReboot()
    }

    FileView {
        path: (Quickshell.env("XDG_CACHE_HOME") || Quickshell.env("HOME") + "/.cache") + "/overdrive/updates.json"
        watchChanges: true
        onFileChanged: reload()
        onLoaded: {
            let s;
            try {
                s = JSON.parse(text());
            } catch (e) {
                return;
            }
            const sys = s.system || {};
            root.repo = sys.repo || 0;
            root.aur = sys.aur || 0;
            root.news = sys.news_unread || 0;
            root.kernel = !!sys.kernel;
            root.overdrive = !!(s.overdrive && s.overdrive.available);
            root.extensions = (s.extensions || []).reduce((n, e) => n + (e.incoming || 0), 0);
            root.stale = !!s.stale;
            root.checked = s.checked || "";
            const p = s.pending || {};
            root.checkReboot();
            root.packages = (p.repo || []).map(x => ({ name: x.name, from: x.from, to: x.to, aur: false })).concat((p.aur || []).map(x => ({ name: x.name, from: x.from, to: x.to, aur: true })));
        }
    }
}
