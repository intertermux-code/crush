package model

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// currentMode is the mode the mode menu checks. Planning wins over the
// permission mode, as on the badge.
func (m *UI) currentMode() dialog.Mode {
	if m.mode == uiInputModePlan {
		return dialog.ModePlan
	}
	switch m.permModeCached() {
	case permission.PermissionModeSysadmin:
		return dialog.ModeSysadmin
	case permission.PermissionModeYolo:
		return dialog.ModeYolo
	}
	return dialog.ModeNormal
}

// selectMode switches to target, whichever key or menu asked for it. Plan keeps the
// permission mode, while each coding mode codes
// with exactly its own. Only moving between planning and coding switches
// agents, so only that waits for the agent to finish.
func (m *UI) selectMode(target dialog.Mode) tea.Cmd {
	if target == m.currentMode() {
		return nil
	}
	if m.modeSwitching {
		return reportModeSwitching()
	}
	if target == dialog.ModePlan {
		return m.setInputMode(uiInputModePlan, nil)
	}
	perm := modePermission(target)
	if m.mode == uiInputModePlan {
		return m.setInputMode(uiInputModeCode, &perm)
	}
	m.setPermissionMode(perm)
	return modeBanner(uiInputModeCode, perm)
}

// modePermission is the permission mode a coding mode runs with.
func modePermission(mode dialog.Mode) permission.PermissionMode {
	switch mode {
	case dialog.ModeYolo:
		return permission.PermissionModeYolo
	case dialog.ModeSysadmin:
		return permission.PermissionModeSysadmin
	}
	return permission.PermissionModeNormal
}

// toggleInputMode advances the Shift+Tab cycle (code -> plan -> YOLO -> code).
// Sysadmin is not a stop, but leaves for code as YOLO does.
func (m *UI) toggleInputMode() tea.Cmd {
	switch m.currentMode() {
	case dialog.ModePlan:
		return m.switchPlanToYolo()
	case dialog.ModeNormal:
		return m.selectMode(dialog.ModePlan)
	default:
		return m.selectMode(dialog.ModeNormal)
	}
}

// switchPlanToYolo leaves plan mode for YOLO coding, or for sysadmin when
// that was carried into the plan.
func (m *UI) switchPlanToYolo() tea.Cmd {
	if m.permModeCached() == permission.PermissionModeSysadmin {
		return m.selectMode(dialog.ModeSysadmin)
	}
	return m.selectMode(dialog.ModeYolo)
}

// toggleYolo flips YOLO. It only exists while coding, so turning it on from
// plan mode leaves plan mode.
func (m *UI) toggleYolo() tea.Cmd {
	if m.mode == uiInputModePlan {
		return m.switchPlanToYolo()
	}
	return m.toggleModeAndReport(permission.PermissionModeYolo)
}

// toggleMode flips the permission mode between target and Normal. It reports
// whether target is now the active mode.
func (m *UI) toggleMode(target permission.PermissionMode) (enabled bool) {
	mode := permission.PermissionModeNormal
	if m.com.Workspace.PermissionMode() != target {
		mode = target
		enabled = true
	}
	m.setPermissionMode(mode)
	return enabled
}

// toggleModeAndReport flips the permission mode and announces it, with the
// same banner as the Shift+Tab cycle when target turns on.
func (m *UI) toggleModeAndReport(target permission.PermissionMode) tea.Cmd {
	if m.modeSwitching {
		return reportModeSwitching()
	}
	if m.toggleMode(target) {
		return modeBanner(uiInputModeCode, target)
	}
	if target == permission.PermissionModeSysadmin {
		return util.ReportInfo("Sysadmin mode disabled")
	}
	return util.ReportInfo("Yolo mode disabled")
}

// Mode banner copy shown in the status bar after switching modes.
const (
	planModeBannerMsg     = "Plan with Crush before generating any code."
	yoloModeBannerMsg     = "System level commands stay blocked. The rest run unprompted."
	sysadminModeBannerMsg = "All commands are unblocked. Use wisely."
	codeModeBannerMsg     = "Back to coding. Tools that need permission ask first."
)

// modeBanner announces the mode the UI just landed in.
func modeBanner(mode uiInputMode, perm permission.PermissionMode) tea.Cmd {
	switch {
	case mode == uiInputModePlan:
		return util.CmdHandler(util.InfoMsg{Type: util.InfoTypePlan, Msg: planModeBannerMsg})
	case perm == permission.PermissionModeSysadmin:
		return util.CmdHandler(util.InfoMsg{Type: util.InfoTypeSysadmin, Msg: sysadminModeBannerMsg})
	case perm == permission.PermissionModeYolo:
		return util.CmdHandler(util.InfoMsg{Type: util.InfoTypeYolo, Msg: yoloModeBannerMsg})
	default:
		return util.CmdHandler(util.InfoMsg{Type: util.InfoTypeCode, Msg: codeModeBannerMsg})
	}
}

// reportModeSwitching says a mode switch is still in flight.
func reportModeSwitching() tea.Cmd {
	return util.ReportInfo("Switching input mode, one moment...")
}

// setInputMode switches the main agent to target, unless a run is active. A
// non-nil perm is applied once the switch succeeds; nil leaves the
// permission mode alone.
func (m *UI) setInputMode(target uiInputMode, perm *permission.PermissionMode) tea.Cmd {
	if m.isAgentBusy() {
		return util.ReportWarn("Agent is busy, please wait before switching input mode...")
	}
	agentID := config.AgentPlan
	if target == uiInputModeCode {
		agentID = config.AgentCoder
	}

	m.modeSwitching = true
	return func() tea.Msg {
		err := m.com.Workspace.AgentSetMain(agentID)
		if err == nil {
			err = m.com.Workspace.UpdateAgentModel(context.Background())
		}
		return modeSwitchedMsg{
			mode: target,
			perm: perm,
			err:  err,
		}
	}
}

// applyModeSwitch finalizes an input-mode switch once the backend has
// settled. On error the previous mode is kept so the editor never claims a
// mode the server's active agent does not match.
func (m *UI) applyModeSwitch(msg modeSwitchedMsg) []tea.Cmd {
	if msg.err != nil {
		return []tea.Cmd{util.ReportError(msg.err)}
	}
	m.mode = msg.mode
	m.modeAdopted = false
	if msg.perm != nil {
		m.setPermissionMode(*msg.perm)
	} else {
		// A probe from before the switch would switch the mode back.
		m.busyFetchGen++
		m.setEditorPrompt(m.permModeCached())
	}
	var cmds []tea.Cmd
	if msg.continueSessionID != "" && m.session != nil && m.session.ID == msg.continueSessionID {
		cmds = append(cmds, m.sendMessageInternal("Implement the plan.", true))
	}
	return append(cmds, modeBanner(msg.mode, m.permModeCached()))
}

// modeSwitchedMsg reports that the async agent switch started by
// setInputMode has finished (successfully or not).
type modeSwitchedMsg struct {
	continueSessionID string
	mode              uiInputMode
	perm              *permission.PermissionMode
	err               error
}

// followMainAgent adopts the input mode of the workspace's main agent and
// reports whether the mode changed. Every client of a server workspace
// shares that agent, so this is how a switch another client made shows
// here. It never switches the agent itself, and it leaves the mode alone
// while this client's own switch is in flight or when the agent is unknown,
// as with a server too old to report it.
func (m *UI) followMainAgent(agent string) bool {
	if m.modeSwitching {
		return false
	}
	mode := m.mode
	switch agent {
	case config.AgentCoder:
		mode = uiInputModeCode
	case config.AgentPlan:
		mode = uiInputModePlan
	}
	if mode == m.mode {
		return false
	}
	m.mode = mode
	m.modeAdopted = true
	return true
}
