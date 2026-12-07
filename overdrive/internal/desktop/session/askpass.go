package session

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"overdrive/internal/core/cli"
)

// askpassWait is how long the dialog may stay open before the ssh run gives up.
const askpassWait = 3 * time.Minute

func init() {
	cli.Provide("askpass", "ask", cli.Handler{Run: askpass})
}

// askpass is the SSH_ASKPASS program (/usr/bin/overdrive-askpass): it opens a private socket,
// asks the shell to show the dialog and send the answer there, and prints the answer.
func askpass(env *cli.Env, args []string) int {
	prompt := strings.Join(args, " ")
	if prompt == "" {
		prompt = "Passphrase:"
	}
	secret, err := askShell(env, prompt)
	if err != nil {
		fmt.Fprintf(env.Errw(), "overdrive-askpass: %v\n", err)
		return cli.ExitFailed
	}
	fmt.Fprintln(env.Stdout, secret)
	return cli.ExitOK
}

func askShell(env *cli.Env, prompt string) (string, error) {
	dir := filepath.Join(env.Roots.Runtime, "overdrive")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	sock := filepath.Join(dir, "askpass-"+hex.EncodeToString(b)+".sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return "", err
	}
	defer os.Remove(sock)
	defer ln.Close()
	if err := os.Chmod(sock, 0o600); err != nil {
		return "", err
	}
	if out, err := env.Run.Output(env.Ctx, "qs", "-c", "overdrive", "ipc", "call", "askpass", "ask", prompt, sock); err != nil {
		return "", fmt.Errorf("the shell did not open the dialog: %v %s", err, strings.TrimSpace(out))
	}
	_ = ln.(*net.UnixListener).SetDeadline(time.Now().Add(askpassWait))
	c, err := ln.Accept()
	if err != nil {
		return "", errors.New("no answer from the dialog")
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	line, err := bufio.NewReaderSize(c, 4096).ReadString('\n')
	if err != nil {
		return "", errors.New("no answer from the dialog")
	}
	// the dialog sends "ok <secret>" or "cancel"
	secret, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "ok ")
	if !ok {
		return "", errors.New("cancelled")
	}
	return secret, nil
}
