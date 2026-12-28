pragma Singleton
// Starts desktop entries, each in its own scope via uwsm: a child of the shell would share its
// memory cap and die with it. Terminal apps go through Config.terminal.
import QtQuick
import Quickshell

Singleton {
    // the entry's own command in Config.terminal, without field codes such as %U and %f; there are no files to pass
    function inTerminal(entry) {
        return [...Config.terminal, ...(entry.command || []).filter(arg => !/^%[a-zA-Z]$/.test(arg))];
    }

    function desktopId(entry) {
        return entry.id.endsWith(".desktop") ? entry.id : entry.id + ".desktop";
    }

    // what follows `uwsm app --` to start it, quoted for a shell
    function shellCommand(entry) {
        const words = entry.runInTerminal ? inTerminal(entry) : [desktopId(entry)];
        return words.map(w => "'" + w.replace(/'/g, "'\\''") + "'").join(" ");
    }

    function run(entry) {
        if (!entry)
            return;
        if (!entry.runInTerminal) {
            Jobs.open(entry.name, ["uwsm", "app", "--", desktopId(entry)]);
            return;
        }
        Jobs.open(entry.name, ["uwsm", "app", "--", ...inTerminal(entry)], entry.workingDirectory);
    }
}
