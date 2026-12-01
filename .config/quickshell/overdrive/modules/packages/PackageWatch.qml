// Follows pacman's log and posts one notification per finished transaction: what was installed, upgraded,
// downgraded or removed, with a reboot hint when the kernel or a kernel module package changed
import QtQuick
import Quickshell
import Quickshell.Io

Scope {
    id: root

    // packages whose change only takes effect after a reboot
    readonly property var needsReboot: /^(linux(-lts|-zen|-hardened)?|nvidia(-open)?(-dkms)?|nvidia-utils|systemd|mesa|amd-ucode|intel-ucode)$/
    property var pending: null

    function fresh() {
        return { upgraded: [], installed: [], downgraded: [], removed: [], reinstalled: [] };
    }

    function line(text) {
        if (text.includes("[ALPM] transaction started")) {
            pending = fresh();
            return;
        }
        const m = text.match(/\[ALPM\] (upgraded|installed|downgraded|removed|reinstalled) (\S+) \((.*)\)$/);
        if (m) {
            if (!pending)
                pending = fresh();
            pending[m[1]].push({ name: m[2], version: m[3].replace(" -> ", " → ") });
            return;
        }
        if (text.includes("[ALPM] transaction completed") && pending) {
            post(pending);
            pending = null;
        }
    }

    function post(t) {
        const kinds = ["upgraded", "installed", "downgraded", "removed", "reinstalled"].filter(k => t[k].length > 0);
        if (kinds.length === 0)
            return;
        const all = kinds.reduce((out, k) => out.concat(t[k].map(p => Object.assign({ kind: k }, p))), []);
        const summary = kinds.map(k => t[k].length + " " + k.toUpperCase()).join(" · ");
        const shown = all.slice(0, 4).map(p => p.name + " " + p.version);
        if (all.length > 4)
            shown.push("and " + (all.length - 4) + " more");
        const reboot = all.some(p => p.kind !== "removed" && root.needsReboot.test(p.name));
        const body = shown.join("\n") + (reboot ? "\nReboot to use the new kernel and drivers." : "");
        Quickshell.execDetached(["notify-send", "-a", "pacman", "-i", "package-x-generic", summary, body]);
        // the bar's update count reads the cache this rewrites
        Quickshell.execDetached([Quickshell.env("HOME") + "/.local/bin/overdrive-updates"]);
    }

    // from the end of the log on; --pid ties tail to the shell, so a restart leaves none behind
    Process {
        running: true
        command: ["sh", "-c", "exec tail -n 0 -F --pid=\"$PPID\" /var/log/pacman.log 2>/dev/null"]
        stdout: SplitParser {
            onRead: data => root.line(data)
        }
    }
}
