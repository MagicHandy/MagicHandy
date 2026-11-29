package httpapi

import (
	"context"
	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
)

func (s *Server) autopilotEdgePlan(settings config.Settings, planner config.LLMSettings) string {
	if !settings.Autopilot.AllowEdgeControls || !edgeFeedbackEnabled(planner) || settings.LLM.MotionGenerationMode == config.LLMMotionModeOff {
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

func (s *Server) completeAutopilotProposal(ctx context.Context, service chat.AutopilotService, kind chat.AutopilotKind, settings config.Settings, request chat.Request) (chat.AutopilotResponse, error) {
	if kind != chat.AutopilotKindMotion {
		return service.Complete(ctx, kind, request)
	}
	plan := s.autopilotEdgePlan(settings, settings.LLM)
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
	planner, err := cfg.LLM.PlanningSettings()
	if err != nil || plan == "" || s.autopilotEdgePlan(cfg, planner) != plan || ctx.Err() != nil {
		return modes.ErrEdgeChanged
	}
	session, seq := s.edgeChatAnchor(ctx)
	t, err := s.modes.AutopilotEdgeTurn(generation, plan, session)
	if err != nil {
		return err
	}
	switch action {
	case chat.EdgeNow:
		_, err = s.modes.EnterEdgeFromChat(ctx, t, seq, edgeFeedbackEnabled(cfg.LLM.ConversationSettings()) && edgePlannerUsesFeedback(cfg.LLM))
	case chat.EdgePause:
		_, err = s.stillEdge(context.WithValue(ctx, edgeChatKey{}, t), false)
	default:
		return modes.ErrEdgeChanged
	}
	if err == nil {
		s.prepareEdgePaces()
	}
	return err
}
