package httpapi

import (
	"context"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
)

// autopilotEdgeControls says which of its own Edge controls Autopilot may use.
type autopilotEdgeControls struct{ now, pause bool }

// autopilotEdgeControlsFor is the one capability gate for Autopilot's own
// Edge controls. The offer, the parsed answer and the application all read
// it from saved settings, so a control the planner is offered is never
// refused later for capability alone. Only the motion planner's capability
// counts; the conversation model's capability scopes a person's own Edge
// feedback and has no say here. Edge now also needs a planner that can choose
// the hold's return, so a planner that cannot is offered Pause only.
func autopilotEdgeControlsFor(settings config.Settings) autopilotEdgeControls {
	if !settings.Autopilot.AllowEdgeControls || settings.LLM.MotionGenerationMode == config.LLMMotionModeOff {
		return autopilotEdgeControls{}
	}
	if !edgeReturnPlannable(settings.LLM) {
		// The Decisions service is an advanced planner (see ModelRouting)
		// whatever the conversation model is. PlanningSettings would resolve
		// it to the conversation model, so its level is not read from there.
		return autopilotEdgeControls{pause: true}
	}
	planner, err := settings.LLM.PlanningSettings()
	if err != nil || !edgeFeedbackEnabled(planner) {
		return autopilotEdgeControls{}
	}
	return autopilotEdgeControls{now: true, pause: true}
}

func (c autopilotEdgeControls) any() bool { return c.now || c.pause }

func (c autopilotEdgeControls) allows(action string) bool {
	switch action {
	case chat.EdgeNow:
		return c.now
	case chat.EdgePause:
		return c.pause
	default:
		return false
	}
}

// autopilotEdgeChoices lists the allowed controls for a planner that picks
// from named choices.
func autopilotEdgeChoices(controls autopilotEdgeControls) []llm.DecisionChoice {
	var choices []llm.DecisionChoice
	if controls.now {
		choices = append(choices, llm.DecisionChoice{Value: chat.EdgeNow, Description: "Use Edge now for a gentler moving hold if the current context warrants relief."})
	}
	if controls.pause {
		choices = append(choices, llm.DecisionChoice{Value: chat.EdgePause, Description: "Use Pause for complete stillness until the person resumes."})
	}
	return choices
}

// autopilotEdgePlan returns the running plan an Autopilot Edge control would
// act on, or "" when no control is allowed or the motion cannot hold.
func (s *Server) autopilotEdgePlan(settings config.Settings) string {
	if !autopilotEdgeControlsFor(settings).any() {
		return ""
	}
	engine := s.currentMotionEngine()
	if engine == nil {
		return ""
	}
	state := engine.Snapshot()
	if !state.AllowsMovingHold() || state.Target.Source == "edge" {
		return ""
	}
	return state.PlanID
}

// mapAutopilotEdgeResponse accepts a chosen control only under the gate that
// offered it.
func mapAutopilotEdgeResponse(response chat.AutopilotResponse, settings config.Settings) (modes.Decision, error) {
	if response.EdgePlanID == "" || !autopilotEdgeControlsFor(settings).allows(response.EdgeAction) {
		return modes.Decision{}, modes.ErrEdgeChanged
	}
	return modes.Decision{Hold: true, Abstain: true, EdgeAction: response.EdgeAction, EdgePlanID: response.EdgePlanID}, nil
}

func (s *Server) completeAutopilotProposal(ctx context.Context, service chat.AutopilotService, kind chat.AutopilotKind, request chat.Request) (chat.AutopilotResponse, error) {
	if kind != chat.AutopilotKindMotion {
		return service.Complete(ctx, kind, request)
	}
	// The button offer names both controls. Planners that cannot choose a
	// hold's return never reach this path (they pick from named choices).
	saved, _ := s.store.Snapshot()
	plan := ""
	if autopilotEdgeControlsFor(saved).now {
		plan = s.autopilotEdgePlan(saved)
	}
	if plan == "" {
		return service.Complete(ctx, kind, request)
	}
	buttons := chat.NewAutopilotEdgeProvider(service.Provider, service.Capabilities.ActionSchemaObjectRoot)
	service.Provider = buttons
	response, err := service.Complete(ctx, kind, request)
	if buttons.Selected != "" && ctx.Err() == nil {
		return chat.AutopilotResponse{EdgeAction: buttons.Selected, EdgePlanID: plan}, nil
	}
	return response, err
}

func (s *Server) applyAutopilotEdge(ctx context.Context, action, plan string, generation uint64) error {
	cfg, _ := s.store.Snapshot()
	if plan == "" || !autopilotEdgeControlsFor(cfg).allows(action) || s.autopilotEdgePlan(cfg) != plan || ctx.Err() != nil {
		return modes.ErrEdgeChanged
	}
	session, seq := s.edgeChatAnchor(ctx)
	t, err := s.modes.AutopilotEdgeTurn(generation, plan, session)
	if err != nil {
		return err
	}
	switch action {
	case chat.EdgeNow:
		// Autonomous entries always scope their own feedback; the modes
		// manager ignores the button-press scope flag for them.
		_, err = s.modes.EnterEdgeFromChat(ctx, t, seq, false)
	case chat.EdgePause:
		_, err = s.stillEdge(context.WithValue(ctx, edgeChatKey{}, t), false)
	}
	if err == nil {
		s.prepareEdgePaces()
	}
	return err
}
