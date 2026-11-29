pragma Singleton
// Pending package updates, from the cache overdrive-updates writes (total, repo, AUR)
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int total: 0
    property int repo: 0
    property int aur: 0

    // open a terminal running paru, then recount once it closes
    function update() {
        Quickshell.execDetached([...Config.terminal, "sh", "-c", "paru; \"$HOME/.local/bin/overdrive-updates\"; printf '\\npress enter to close'; read -r _"]);
    }

    FileView {
        path: (Quickshell.env("XDG_CACHE_HOME") || Quickshell.env("HOME") + "/.cache") + "/overdrive/updates"
        watchChanges: true
        onFileChanged: reload()
        onLoaded: {
            const p = text().trim().split(/\s+/).map(Number);
            root.total = p[0] || 0;
            root.repo = p[1] || 0;
            root.aur = p[2] || 0;
        }
    }
}
