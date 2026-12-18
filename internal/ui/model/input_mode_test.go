package model

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
	"github.com/stretchr/testify/require"
)

func TestModeSwitchKeepsPermissionChangedMeanwhile(t *testing.T) {
	t.Parallel()
	u, ws := newPlanUI(t, "sess-1")
	u.mode = uiInputModeCode
	seedYolo(u, ws, true)

	cmd := u.selectMode(dialog.ModePlan)
	// As when another client changes the shared mode.
	u.setPermissionMode(permission.PermissionModeNormal)
	applyModeSwitchMsg(u, cmd)
	require.Equal(t, uiInputModePlan, u.mode)
	require.Equal(t, permission.PermissionModeNormal, ws.permMode)
}

func TestPermissionTogglesWaitForModeSwitch(t *testing.T) {
	t.Parallel()
	for _, toggle := range []func(*UI) tea.Cmd{
		(*UI).toggleYolo,
		func(u *UI) tea.Cmd { return u.toggleModeAndReport(permission.PermissionModeSysadmin) },
	} {
		u, ws := newPlanUI(t, "sess-1")
		u.mode = uiInputModeCode
		seedYolo(u, ws, true)
		u.modeSwitching = true

		info, ok := toggle(u)().(util.InfoMsg)
		require.True(t, ok)
		require.Equal(t, util.InfoTypeInfo, info.Type)
		require.Equal(t, permission.PermissionModeYolo, ws.permMode)
	}
}

func TestFailedModeSwitchKeepsPermission(t *testing.T) {
	t.Parallel()
	u, ws := newPlanUI(t, "sess-1")
	perm := permission.PermissionModeYolo
	u.applyModeSwitch(modeSwitchedMsg{mode: uiInputModeCode, perm: &perm, err: errors.New("boom")})
	require.Equal(t, uiInputModePlan, u.mode)
	require.Equal(t, permission.PermissionModeNormal, ws.permMode)
}

func TestBlockedPlanHandoffCanBeReopened(t *testing.T) {
	t.Parallel()
	u, ws := newPlanUI(t, "sess-1")
	u.setPlanReadyPending("sess-1")
	u.agentBusyCache.set(true)
	u.openPlanHandoff()

	info, ok := u.activeInline.(*dialog.PlanHandoffInline).OnConfirm(true)().(util.InfoMsg)
	require.True(t, ok)
	require.Equal(t, util.InfoTypeWarn, info.Type)
	require.Equal(t, "sess-1", u.planReadySessionID)
	require.Equal(t, permission.PermissionModeNormal, ws.permMode)
	require.Empty(t, ws.setMainCalledWith)
}
