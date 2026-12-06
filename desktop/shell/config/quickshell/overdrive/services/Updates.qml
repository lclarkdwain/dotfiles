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

    function run(script) {
        Quickshell.execDetached([...Config.promptTerminal, "sh", "-c", script + "; overdrive update --check >/dev/null; printf '\\npress enter to close'; read -r _"]);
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
