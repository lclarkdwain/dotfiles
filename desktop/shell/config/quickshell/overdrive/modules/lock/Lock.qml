// Session lock on every screen; IPC target "lock" (lock, preview, isLocked); a flag file re-locks after a crash
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import qs.services

Scope {
    id: root

    property bool preview: false
    readonly property string flag: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-locked"

    // survives hot reloads: a reloaded WlSessionLock that starts unlocked would unlock the session
    PersistentProperties {
        id: persist
        reloadableId: "overdriveLock"
        property bool locked: false

        // a reload while locked brings a fresh LockAuth: point it back at the lock
        onReloaded: if (locked) lockAuth.reset("lock")
    }

    Binding {
        target: Session
        property: "locked"
        value: persist.locked
    }

    function engage() {
        // locking again during the unlock animation cancels it
        if (persist.locked) {
            if (lockAuth.granted)
                lockAuth.reset("lock");
            return;
        }
        preview = false;
        lockAuth.reset("lock");
        lockAuth.fails = 0;
        persist.locked = true;
    }

    // only ever called after PAM accepted the password for this lock
    function release() {
        persist.locked = false;
        Quickshell.execDetached(["rm", "-f", flag]);
        lockAuth.reset("");
    }

    function closePreview() {
        preview = false;
        lockAuth.reset("");
    }

    LockAuth {
        id: lockAuth
        onUnlocked: realm => {
            if (realm === "preview")
                root.closePreview();
            else if (persist.locked)
                root.release();
        }
    }

    LockData {
        id: lockData
        active: persist.locked || root.preview
    }

    WlSessionLock {
        id: session

        locked: persist.locked

        // the flag follows the compositor's confirmation, not the request
        onSecureChanged: if (secure) Quickshell.execDetached(["touch", root.flag])
        // refused or ended from outside: forget it, so the next start does not lock for nothing
        onLockedChanged: {
            if (!locked && persist.locked) {
                persist.locked = false;
                Quickshell.execDetached(["rm", "-f", root.flag]);
                lockAuth.reset("");
            }
        }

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
            if (persist.locked)
                return;
            if (root.preview) {
                root.closePreview();
            } else {
                lockAuth.reset("preview");
                root.preview = true;
            }
        }
        // true only once the compositor confirms the lock
        function isLocked(): bool {
            return session.secure;
        }
    }
}
