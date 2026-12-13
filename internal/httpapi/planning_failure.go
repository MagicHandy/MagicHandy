package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
)

const lastPlanningFailureKey = "diagnostics.last_planning_failure.v1"

// The model can influence arbitrary error text, including through field
// names. Only send known geometry names and resolved numeric constraints.
func planningRejection(err error) modes.PlanningRejection {
	var conflict *chat.LayeredGeometryConflict
	var cloud *llm.CloudError
	switch {
	case errors.As(err, &conflict):
		return modes.PlanningRejection{Reason: "geometry", Correction: fmt.Sprintf("The last plan was rejected. %s requires %s. Use that geometry without conflicting refinements, or omit it for custom widths. Keep the requested effect.", conflict.Geometry, conflict.Expected)}
	case errors.Is(err, context.DeadlineExceeded):
		return modes.PlanningRejection{Reason: "timeout"}
	case errors.As(err, &cloud):
		return modes.PlanningRejection{Reason: "provider"}
	default:
		if correction := chat.AutopilotEditCorrection(err); correction != "" {
			return modes.PlanningRejection{Reason: "geometry", Correction: correction}
		}
		return modes.PlanningRejection{Reason: "planning"}
	}
}

// Keep exactly one small diagnostic even if no engine plan was installed.
// Neither model text, errors, account nor device identifiers enter this record.
type planningFailure struct {
	At            time.Time `json:"at"`
	Mode          string    `json:"motion_mode"`
	Capability    string    `json:"capability"`
	Reason        string    `json:"reason"`
	Attempts      int       `json:"attempts"`
	LatencyMillis int64     `json:"latency_ms"`
}

func (f planningFailure) valid() bool {
	return slices.Contains([]string{"geometry", "timeout", "provider", "planning", "not_connected", "not_selected", "stale", "stopped", "testing", "max_zero", "below_motor_step", "level_zero"}, f.Reason) &&
		slices.Contains([]string{config.LLMMotionModeLayered, config.LLMMotionModeCreativeV2, config.LLMMotionModeDynamic, config.LLMMotionModePattern, config.LLMMotionModeOff}, f.Mode) &&
		slices.Contains(config.ModelCapabilityLevels(), f.Capability) && f.Attempts >= 0 && f.Attempts <= 255 && f.LatencyMillis >= 0 && !f.At.IsZero()
}

func (s *Server) recordPlanningFailure(reason string, attempts int, latency time.Duration) {
	if s.planningArchive == nil {
		return
	}
	seq := s.planningSequence.Add(1)
	settings, _ := s.store.Snapshot()
	role, err := settings.LLM.PlanningSettings()
	if err != nil {
		role = settings.LLM
	}
	if reason == "" {
		reason = "planning"
	}
	f := planningFailure{At: time.Now().UTC(), Mode: settings.LLM.MotionGenerationMode, Capability: role.ModelCapabilityLevel(), Reason: reason, Attempts: attempts, LatencyMillis: latency.Milliseconds()}
	if !f.valid() {
		return
	}
	if data, err := json.Marshal(f); err == nil {
		s.planningArchive.record(seq, data)
	}
}

func (s *Server) lastPlanningFailure(ctx context.Context) *planningFailure {
	if s.planningArchive == nil {
		return nil
	}
	data := s.planningArchive.snapshot()
	if data == nil {
		err := s.store.Datastore().SQL().QueryRowContext(ctx, "SELECT value FROM app_kv WHERE key=? AND length(value)<=1024", lastPlanningFailureKey).Scan(&data)
		if err != nil {
			return nil
		}
	}
	var f planningFailure
	if len(data) > 1024 || json.Unmarshal(data, &f) != nil || !f.valid() {
		return nil
	}
	return &f
}
