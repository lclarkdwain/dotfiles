package doctor

import (
	"strings"
	"testing"
)

func TestCheckCheckout(t *testing.T) {
	env, fake := sandbox(t, nil)
	if got := checkCheckout(env); len(got) != 1 || got[0].Severity != OK {
		t.Fatalf("release mode: %+v", got)
	}

	env.Checkout = "/co"
	hooks, email := "git -C /co config --get core.hooksPath", "git -C /co config --get user.email"
	got := checkCheckout(env)
	if len(got) != 2 || !got[0].Fixable || got[1].Fixable {
		t.Fatalf("hooks off, no email: %+v", got)
	}
	if fix := fixCheckout(env, got[0]); len(fix) != 1 || strings.Join(fix[0], " ") != "git -C /co config core.hooksPath .githooks" {
		t.Errorf("fix %v", fix)
	}
	if fix := fixCheckout(env, got[1]); fix != nil {
		t.Errorf("the email finding has no fixer: %v", fix)
	}

	fake.Outputs[hooks], fake.Outputs[email] = ".githooks\n", "a@example.com\n"
	if got := checkCheckout(env); len(got) != 1 || got[0].Severity != OK {
		t.Errorf("hooks on, email set: %+v", got)
	}
}
