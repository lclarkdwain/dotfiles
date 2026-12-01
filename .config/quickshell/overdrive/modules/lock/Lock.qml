// Session lock on every screen; IPC target "lock" (lock, preview, isLocked); a flag file re-locks after a crash
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland

Scope {
    id: root

    property bool preview: false
    readonly property string flag: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-locked"

    function engage() {
        if (session.locked)
            return;
        preview = false;
        lockAuth.reset();
        Quickshell.execDetached(["touch", flag]);
        session.locked = true;
    }

    // only ever called after PAM accepts the password
    function release() {
        session.locked = false;
        Quickshell.execDetached(["rm", "-f", flag]);
        lockAuth.reset();
    }

    LockAuth {
        id: lockAuth
        onUnlocked: root.preview ? root.closePreview() : root.release()
    }

    LockData {
        id: lockData
        active: session.locked || root.preview
    }

    function closePreview() {
        preview = false;
        lockAuth.reset();
    }

    WlSessionLock {
        id: session

        WlSessionLockSurface {
            color: "black"

            LockSurface {
                anchors.fill: parent
                auth: lockAuth
                stats: lockData
            }
        }
    }

    LazyLoader {
        active: root.preview

        FloatingWindow {
            title: "overdrive lock preview"
            implicitWidth: 1440
            implicitHeight: 900
            color: "black"

            LockSurface {
                anchors.fill: parent
                auth: lockAuth
                stats: lockData
                preview: true
                onClosePreview: root.closePreview()
            }
        }
    }

    // the flag survived a crash while locked: lock again
    Process {
        running: true
        command: ["test", "-e", root.flag]
        onExited: code => {
            if (code === 0)
                root.engage();
        }
    }

    IpcHandler {
        target: "lock"

        function lock(): void {
            root.engage();
        }
        function preview(): void {
            if (!session.locked)
                root.preview ? root.closePreview() : (lockAuth.reset(), root.preview = true);
        }
        function isLocked(): bool {
            return session.locked;
        }
    }
}
