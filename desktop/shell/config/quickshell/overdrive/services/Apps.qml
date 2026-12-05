pragma Singleton
// Starts desktop entries, each in its own scope via uwsm: a child of the shell would share its
// memory cap and die with it. Terminal apps go through Config.terminal.
import QtQuick
import Quickshell

Singleton {
    function run(entry) {
        if (!entry)
            return;
        if (!entry.runInTerminal) {
            Quickshell.execDetached(["uwsm", "app", "--", entry.id.endsWith(".desktop") ? entry.id : entry.id + ".desktop"]);
            return;
        }
        // drop field codes such as %U and %f; there are no files to pass
        const command = (entry.command || []).filter(arg => !/^%[a-zA-Z]$/.test(arg));
        Quickshell.execDetached({
            command: ["uwsm", "app", "--", ...Config.terminal, ...command],
            workingDirectory: entry.workingDirectory || Quickshell.env("HOME")
        });
    }
}
