package model

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/stretchr/testify/require"
)

func TestExternalEditorOpensWhileAgentBusy(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp) // Windows.
	t.Setenv("EDITOR", "vi")

	for name, open := range map[string]func(*UI) tea.Cmd{
		"key": func(u *UI) tea.Cmd {
			return u.handleKeyPressMsg(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
		},
		"palette": func(u *UI) tea.Cmd {
			return u.handleDialogAction(dialog.ActionExternalEditor{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			u := newFrameTestUI(t)
			u.focus = uiFocusEditor
			u.textarea.SetValue("ls")
			u.bangMode = true
			u.agentBusyCache.set(true)

			require.NotNil(t, open(u))
			drafts, err := filepath.Glob(filepath.Join(tmp, "msg_*.md"))
			require.NoError(t, err)
			require.Len(t, drafts, 1, "the draft is handed to the editor")
			content, err := os.ReadFile(drafts[0])
			require.NoError(t, err)
			require.Equal(t, "!ls", string(content))
			require.NoError(t, os.Remove(drafts[0]))
		})
	}
}
