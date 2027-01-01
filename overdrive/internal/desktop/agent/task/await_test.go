package task

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAwait(t *testing.T) {
	s := Chats(t.TempDir() + "/chats")
	c := Chat{Repo: "/x/api", Account: "a", Work: true, Created: time.Now()}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if s.Awaits(c.ID) {
		t.Error("nothing waits yet")
	}
	ended := make(chan bool, 1)
	go func() {
		called, err := s.Await(ctx, c.ID)
		ended <- called && err == nil
	}()
	for !s.Awaits(c.ID) && ctx.Err() == nil {
		time.Sleep(10 * time.Millisecond)
	}
	// news alone is not a call: it may have to wait for its turn
	if err := s.ChangeWork(c.ID, func(w *Work) error { w.News = []string{"x"}; return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
		t.Fatal("it did not wait")
	case <-time.After(2 * awaitLook):
	}
	if err := s.ChangeWork(c.ID, func(w *Work) error { w.Called = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if !<-ended || s.Awaits(c.ID) {
		t.Error("it did not hear the call")
	}

	// a later turn's takes over
	if err := s.ChangeWork(c.ID, func(w *Work) error { w.Called = false; return nil }); err != nil {
		t.Fatal(err)
	}
	go func() {
		called, _ := s.Await(ctx, c.ID)
		ended <- called
	}()
	for !s.Awaits(c.ID) && ctx.Err() == nil {
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(c.ID), "await"), []byte("another"), 0o600); err != nil {
		t.Fatal(err)
	}
	if <-ended || s.Awaits(c.ID) || ctx.Err() != nil {
		t.Error("the older one went on")
	}
}
