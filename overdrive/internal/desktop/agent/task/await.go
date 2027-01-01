package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"overdrive/internal/core/fsops"
)

// Overdrive cannot say something to a session that is open in a terminal: going on with it from outside ends it there. So
// a process waits inside each work's session, from the end of a turn, and wakes it when it is called.

func (s Chats) awaitLock(id string) string { return filepath.Join(s.Dir(id), "await.lock") }

// awaitLook is how often the one that waits looks.
const awaitLook = 500 * time.Millisecond

// Await waits until the work is called, and is false when nothing is left to wait for: its session ended, or a later turn
// has a process of its own.
func (s Chats) Await(ctx context.Context, id string) (called bool, err error) {
	if _, err := s.Load(id); err != nil {
		return false, err
	}
	session, me, file := os.Getppid(), strconv.Itoa(os.Getpid()), filepath.Join(s.Dir(id), "await")
	if err := fsops.WriteFile(file, []byte(me), 0o600); err != nil {
		return false, err
	}
	var unlock func()
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	tick := time.NewTicker(awaitLook)
	defer tick.Stop()
	for {
		if b, err := os.ReadFile(file); err != nil || string(b) != me || os.Getppid() != session {
			return false, err
		}
		if unlock == nil { // the one before it lets go when it sees that it is not the newest
			if unlock, err = fsops.Lock(s.awaitLock(id)); err != nil && !errors.Is(err, fsops.ErrLocked) {
				return false, err
			}
		}
		if unlock != nil {
			if w, err := s.Work(id); err != nil || w.Called {
				return err == nil, err
			}
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-tick.C:
		}
	}
}

// Awaits reports whether something waits in the work's session.
func (s Chats) Awaits(id string) bool {
	unlock, err := fsops.Lock(s.awaitLock(id))
	if err == nil {
		unlock()
	}
	return errors.Is(err, fsops.ErrLocked)
}
