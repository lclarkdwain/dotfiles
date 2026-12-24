pragma Singleton
// The app store's install run (ADR 0022). A transient user unit, so closing the window or restarting the shell
// never stops one halfway; the shell only follows its log. The first line names the run, the last says how it ended.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // the app being installed, or the last one: { id, ref, name, title, total }; null when there is nothing to tell
    property var app: null
    property bool active: false
    property int exit: 0
    property var lines: []
    // the page is up, so it shows how the run ends; otherwise a notification does
    property bool watched: false
    signal ended(string name, bool ok)

    readonly property bool failed: app !== null && !active && exit !== 0
    readonly property string status: {
        if (!app)
            return "";
        const what = app.title.toUpperCase();
        if (failed)
            return (why().includes(app.name) ? "" : what + ": ") + why();
        if (!active)
            return ["INSTALLED " + what, ...lines.filter(l => app.ref.startsWith("flatpak:") && l.startsWith("warning: ")).map(l => l.slice(9))].join("\n");
        if (lines.some(l => l.startsWith("==> flatpak"))) {
            const parts = lines.filter(l => l.startsWith("Installing ")).length;
            return "INSTALLING " + what + "   " + (parts > 0 ? Math.min(parts, app.total) + " of " + app.total : "starting");
        }
        if (!lines.some(l => l.startsWith("==> pacman")))
            return "INSTALLING " + what + "   " + (lines.some(l => l.startsWith("==> pkexec")) ? "waiting for your password" : "starting");
        const done = lines.filter(l => l.startsWith("installing ")).length;
        if (lines.some(l => l.startsWith(":: Running post-transaction hooks")))
            return "INSTALLING " + what + "   finishing";
        return "INSTALLING " + what + "   " + (done > 0 ? done + " of " + app.total : "downloading and checking");
    }

    // pacman's first complaint and overdrive's conclusion
    function why() {
        if (exit < 0)
            return lines.length > 0 ? lines[lines.length - 1] : "interrupted; look at the app again to see if it is installed";
        const errors = lines.filter(l => l.startsWith("error: ") && !l.startsWith("error: pacman -S")).map(l => l.slice(7));
        if (errors.length === 0)
            return "exit code " + exit;
        const last = errors[errors.length - 1];
        return errors[0] === last ? last : last + "\n" + errors[0];
    }

    readonly property string log: Quickshell.env("XDG_RUNTIME_DIR") + "/overdrive/store-ui.log"

    // review is the code of the plan the user was shown; overdrive refuses any other
    function install(source: string, name: string, title: string, review: string, total: int): void {
        if (active || startP.running)
            return;
        app = { id: Date.now(), ref: source + ":" + name, name: name, title: title, total: total };
        lines = [];
        exit = 0;
        active = true;
        startP.command = ["systemd-run", "--user", "--quiet", "--collect", "--unit=overdrive-store-ui", "--expand-environment=no", "sh", "-c",
            'mkdir -p "${1%/*}" && exec >"$1" 2>&1; printf "== %s\\n" "$2"; overdrive --no-color store install "$3" --review "$4" </dev/null; echo "== exit $?"',
            "sh", log, JSON.stringify(app), app.ref, review];
        startP.running = true;
    }

    // the outcome was read
    function clear(): void {
        if (!active)
            app = null;
    }

    // the one line of JSON overdrive --json ends with; null when there is none
    function envelope(text: string): var {
        try {
            return JSON.parse(text);
        } catch (e) {
            return null;
        }
    }

    function errorOf(env: var): string {
        if (!env)
            return "overdrive gave no answer";
        const text = (env.messages || []).filter(m => m.level === "error").map(m => m.text).join("\n");
        return text.startsWith("unknown command") ? "The installed overdrive has no store yet: run overdrive update." : text || "exit code " + env.exit;
    }

    function finish(code: int): void {
        const running = active;
        active = false;
        exit = code;
        if (!running)
            return;
        ended(app.name, code === 0);
        if (!watched) {
            Quickshell.execDetached(["notify-send", "-a", "overdrive", ...(code === 0 ? [] : ["-u", "critical"]), "--",
                code === 0 ? "Installed " + app.title : app.title + " was not installed", code === 0 ? "" : why()]);
            app = null;
        }
    }

    Process {
        id: startP
        stderr: StdioCollector {
            onStreamFinished: if (text.trim() !== "") {
                root.lines = ["could not start: " + text.trim()];
                root.finish(-1);
            }
        }
    }

    // the log may not have existed when the watch on it began
    Timer {
        interval: 500
        running: root.active
        repeat: true
        onTriggered: logFile.reload()
    }

    // a run whose unit died says so, rather than running forever
    Timer {
        interval: 5000
        running: root.active
        repeat: true
        onTriggered: aliveP.running = true
    }

    Process {
        id: aliveP
        command: ["systemctl", "--user", "is-active", "-q", "overdrive-store-ui"]
        onExited: code => {
            if (code !== 0 && root.active)
                gone.restart();
        }
    }

    // the log may have ended in the same moment
    Timer {
        id: gone
        interval: 1200
        onTriggered: if (root.active) root.finish(-1)
    }

    FileView {
        id: logFile
        path: root.log
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            const all = text().split("\n").filter(l => l !== "");
            let app = null;
            try {
                app = JSON.parse((all[0] || "").slice(3));
            } catch (e) {}
            if (!app)
                return;
            const tail = all[all.length - 1];
            const done = all.length > 1 && tail.startsWith("== exit ");
            // not this run's log yet; or, with none here, one that ended before the shell started
            if (root.active ? app.id !== root.app.id : done)
                return;
            root.app = app;
            root.active = true;
            root.lines = all.slice(1, done ? -1 : undefined);
            if (done)
                root.finish(parseInt(tail.slice(8)));
        }
    }
}
