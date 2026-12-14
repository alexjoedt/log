package log

import (
	"bytes"
	"testing"
)

// resetGlobalHooks removes hooks registered during the test.
func resetGlobalHooks(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		globalHooksLock.Lock()
		defer globalHooksLock.Unlock()
		globalHooks = nil
	})
}

func TestRegisterHookReachesExistingLoggers(t *testing.T) {
	resetGlobalHooks(t)
	logger := New(WithWriter(&bytes.Buffer{}))

	var got []string
	RegisterHook(func(e *Entry) error {
		got = append(got, e.Message)
		return nil
	})
	logger.Info("after registration")

	if len(got) != 1 || got[0] != "after registration" {
		t.Errorf("expected the hook to see the entry of a logger created before it, got %v", got)
	}
}
