package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/xaaha/hulak/pkg/utils"
)

func scriptEditor(t *testing.T, body string) (script, started, finished string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scriptEditor uses /bin/sh; skip on windows")
	}
	dir := t.TempDir()
	started = filepath.Join(dir, "started")
	finished = filepath.Join(dir, "finished")
	script = filepath.Join(dir, "editor.sh")
	content := "#!/bin/sh\ntouch '" + started + "'\n" + body + "\ntouch '" + finished + "'\n"
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil { //nolint:gosec // G306 test script needs +x
		t.Fatalf("write editor script: %v", err)
	}
	return script, started, finished
}

func waitForFile(path string) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assertInterrupted(t *testing.T, err error, want os.Signal) {
	t.Helper()
	var interrupted interruptedError
	if !errors.As(err, &interrupted) {
		t.Fatalf("err = %v, want interruptedError", err)
	}
	if interrupted.sig != want {
		t.Errorf("signal = %v, want %v", interrupted.sig, want)
	}
}

func assertNoTempFile(t *testing.T, projectDir, envName string) {
	t.Helper()
	tmp := filepath.Join(projectDir, utils.HiddenProjectName, "edit-"+envName+".json")
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("plaintext temp file %q still exists", tmp)
	}
}

func TestRunEnvEdit_SignalDuringEditor(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		signal         os.Signal
		editorFinishes bool
	}{
		{
			name:   "editor dies on SIGINT",
			body:   `exec sleep 10`,
			signal: syscall.SIGINT,
		},
		{
			name:   "editor dies on SIGTERM",
			body:   `exec sleep 10`,
			signal: syscall.SIGTERM,
		},
		{
			name:           "editor ignores SIGINT and saves after",
			body:           "trap '' INT\nsleep 0.3\nprintf '{\"FOO\":\"changed\"}' > \"$1\"",
			signal:         syscall.SIGINT,
			editorFinishes: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			projectDir := setupVaultProject(t)
			if err := runEnvSet([]string{"FOO", "bar"}, "global", false, ""); err != nil {
				t.Fatalf("seed: %v", err)
			}
			script, started, finished := scriptEditor(t, tc.body)
			t.Setenv("EDITOR", script)

			sigCh := make(chan os.Signal, 1)
			go func() {
				waitForFile(started)
				sigCh <- tc.signal
			}()

			assertInterrupted(t, runEnvEdit(nil, "global", sigCh), tc.signal)
			if _, err := os.Stat(finished); tc.editorFinishes && err != nil {
				t.Error("runEnvEdit returned before the editor exited")
			}
			assertNoTempFile(t, projectDir, "global")
			if got := readStoredValue(t, "global", "FOO"); got != "bar" {
				t.Errorf("FOO = %v, want %q", got, "bar")
			}
		})
	}
}

func TestReadEdited_SignalAfterEditorExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "edit-global.json")
	if err := os.WriteFile(path, []byte(`{"FOO":"changed"}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	sigCh := make(chan os.Signal, 1)
	sigCh <- syscall.SIGTERM

	edited, err := readEdited(path, sigCh)
	assertInterrupted(t, err, syscall.SIGTERM)
	if edited != nil {
		t.Errorf("edited = %q, want nil", edited)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("plaintext temp file %q still exists", path)
	}
}

func TestRunEnvEdit_PendingSignalSkipsWrite(t *testing.T) {
	projectDir := setupVaultProject(t)
	if err := runEnvSet([]string{"FOO", "bar"}, "global", false, ""); err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Setenv("EDITOR", fakeEditor(t, `{"FOO":"changed"}`))

	sigCh := make(chan os.Signal, 1)
	sigCh <- syscall.SIGINT

	assertInterrupted(t, runEnvEdit(nil, "global", sigCh), syscall.SIGINT)
	assertNoTempFile(t, projectDir, "global")
	if got := readStoredValue(t, "global", "FOO"); got != "bar" {
		t.Errorf("FOO = %v, want %q", got, "bar")
	}
}
