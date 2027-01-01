package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"
)

// The daemon's socket (ADR 0029): JSON lines with the messages of ADR 0018. So far it carries one event, which
// says that something changed; nothing is asked through it, and it takes no commands.
const (
	socketInterface = "agent"
	eventChanged    = "changed"
	// nudgeWait is how long a command may take to say that something changed. Nobody waits for the daemon.
	nudgeWait = 100 * time.Millisecond
)

type message struct {
	Interface string            `json:"interface"`
	Event     string            `json:"event"`
	Data      map[string]string `json:"data,omitempty"`
}

func (env *Env) socket() string { return filepath.Join(env.Roots.Runtime, "overdrive", "agent.sock") }

// nudge tells the daemon that what is one of its stores changed. Without a daemon nothing happens: it looks
// again by itself, and the change is in the files.
func (env *Env) nudge(what string) {
	c, err := net.DialTimeout("unix", env.socket(), nudgeWait)
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(nudgeWait))
	line, _ := json.Marshal(message{Interface: socketInterface, Event: eventChanged, Data: map[string]string{"what": what}})
	_, _ = c.Write(append(line, '\n'))
}

// listen opens the socket for the owner alone, and calls heard for each event that arrives. One daemon has it.
func (env *Env) listen(heard func(message)) (net.Listener, error) {
	path := env.socket()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if c, err := net.DialTimeout("unix", path, nudgeWait); err == nil {
		c.Close()
		return nil, errors.New("an agent daemon runs already")
	}
	_ = os.Remove(path) // what one that died left
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return // closed
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				for in := bufio.NewScanner(c); in.Scan(); {
					var m message
					if json.Unmarshal(in.Bytes(), &m) == nil && m.Interface == socketInterface {
						heard(m)
					}
				}
			}()
		}
	}()
	return l, nil
}
