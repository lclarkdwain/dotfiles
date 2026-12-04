// One action under one name: the Hyprland key overdrive:<name> and `qs ipc call <name> toggle` both fire triggered
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io

Scope {
    id: root

    required property string name
    property string description: ""

    signal triggered

    IpcHandler {
        target: root.name
        function toggle(): void { root.triggered(); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: root.name
        description: root.description
        onPressed: root.triggered()
    }
}
