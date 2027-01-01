package task

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	CheckEvents = true
	os.Exit(m.Run())
}
