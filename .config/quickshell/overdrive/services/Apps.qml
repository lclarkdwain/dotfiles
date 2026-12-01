pragma Singleton
// Starts desktop entries; execute() ignores Terminal=true, so terminal apps go through Config.terminal
import QtQuick
import Quickshell

Singleton {
    function run(entry) {
        if (!entry)
            return;
        if (!entry.runInTerminal) {
            entry.execute();
            return;
        }
        // drop field codes such as %U and %f; there are no files to pass
        const command = (entry.command || []).filter(arg => !/^%[a-zA-Z]$/.test(arg));
        Quickshell.execDetached({
            command: [...Config.terminal, ...command],
            workingDirectory: entry.workingDirectory || Quickshell.env("HOME")
        });
    }
}
