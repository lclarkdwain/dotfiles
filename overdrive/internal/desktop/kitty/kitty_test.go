package kitty

import (
	"context"
	"errors"
	"slices"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/run"
)

const signal = "pkill -USR1 -x kitty"

func TestReloadSignalsKitty(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{signal: ""}}
	if err := reload(&cli.Env{Ctx: context.Background(), Run: f}, nil); err != nil {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(f.Calls, []string{signal}) {
		t.Errorf("calls = %q", f.Calls)
	}
}

func TestReloadWithoutKittyIsNotRunning(t *testing.T) {
	f := &run.Fake{Errors: map[string]error{signal: errors.New("exit status 1")}}
	err := reload(&cli.Env{Ctx: context.Background(), Run: f}, nil)
	if !errors.Is(err, cli.ErrNotRunning) {
		t.Fatalf("err = %v, want ErrNotRunning", err)
	}
	if !slices.Equal(f.Calls, []string{signal}) {
		t.Errorf("calls = %q", f.Calls)
	}
}
