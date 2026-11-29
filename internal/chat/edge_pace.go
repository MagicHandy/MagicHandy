package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// EdgePaceChoices are hypothetical targets. Only the pressed direction can run.
type EdgePaceChoices struct {
	Gentler int `json:"gentler"`
	Faster  int `json:"faster"`
}

// PaceChoices prepares both button responses in one strictly bounded request.
func (s EdgeService) PaceChoices(ctx context.Context, state EdgeContext, recent []motion.EdgePaceSample) (EdgePaceChoices, error) {
	lo, hi, current := state.SpeedMin, state.SpeedMax, state.HoldingSpeed
	if lo < 1 || hi > 100 || current < lo || current > hi {
		return EdgePaceChoices{}, errors.New("invalid current holding pace")
	}
	// A button requests a relative nudge. An explicit chat pace has its own
	// full-range contract. In live trials small models otherwise jumped 20→45.
	step := max(2, (current+3)/4)
	lo, hi = max(lo, current-step), min(hi, current+step)
	gentleMax, fastMin := max(lo, current-1), min(hi, current+1)
	schema := fmt.Sprintf(`{"type":"object","properties":{"gentler":{"type":"integer","minimum":%d,"maximum":%d},"faster":{"type":"integer","minimum":%d,"maximum":%d}},"required":["gentler","faster"],"additionalProperties":false}`, lo, gentleMax, fastMin, hi)
	input, _ := json.Marshal(struct {
		Current  int                     `json:"current_pace"`
		Previous int                     `json:"pre_hold_pace"`
		Gentler  [2]int                  `json:"gentler_allowed"`
		Faster   [2]int                  `json:"faster_allowed"`
		Motor    bool                    `json:"motor_tempo,omitempty"`
		Recent   []motion.EdgePaceSample `json:"recent_adjustments_newest_first,omitempty"`
	}{current, state.PreviousSpeed, [2]int{lo, gentleMax}, [2]int{fastMin, hi}, state.TempoOnly, recent})
	prompt := "Choose two alternative paces for ONE tap during a moving Edge hold. Gentler means slightly slower. Faster means slightly quicker. Start from the current holding pace. A single nudge is typically about a tenth to a quarter of that current pace, rounded to an integer. A repeated request in one direction can justify a larger adjustment. Reversing direction can mean the last step overshot. Preserve this movement and leave the return destination alone. Earlier presses are directional clues, never target paces to copy. Equal the current pace only at its limit. Return just the JSON with gentler and faster integers."
	limit := s.MaxTokens
	if limit <= 0 {
		limit = 128
	}
	raw, err := s.Provider.StreamChat(ctx, llm.ChatRequest{Model: s.Model, Messages: []llm.Message{{Role: "system", Content: prompt}, {Role: "user", Content: string(input)}}, JSONSchema: json.RawMessage(schema), Temperature: 0.4, MaxTokens: limit, ReasoningMode: s.ReasoningMode, ReasoningBudgetTokens: s.ReasoningBudgetTokens}, nil)
	var choices EdgePaceChoices
	if err != nil {
		return choices, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&choices) != nil || dec.Decode(new(any)) != io.EOF || choices.Gentler < lo || choices.Gentler > gentleMax || choices.Faster < fastMin || choices.Faster > hi {
		return EdgePaceChoices{}, errors.New("the model returned invalid holding paces")
	}
	return choices, nil
}

// RecentEdgePaces reads the last four applied adjustments from this chat and output family.
func (l *MessageLog) RecentEdgePaces(ctx context.Context, session string, tempo bool) ([]motion.EdgePaceSample, error) {
	rows, err := l.db.SQL().QueryContext(ctx, `SELECT before_pace,after_pace FROM chat_edge_pace_feedback WHERE session_id=? AND tempo_only=? ORDER BY id DESC LIMIT 4`, session, tempo)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []motion.EdgePaceSample
	for rows.Next() {
		var item motion.EdgePaceSample
		if err := rows.Scan(&item.Before, &item.After); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RecordEdgePace stores a completed button adjustment without adding a conversation turn.
func (l *MessageLog) RecordEdgePace(ctx context.Context, session string, tempo bool, sample motion.EdgePaceSample) error {
	_, err := l.db.SQL().ExecContext(ctx, `INSERT INTO chat_edge_pace_feedback(session_id,tempo_only,before_pace,after_pace) VALUES(?,?,?,?)`, session, tempo, sample.Before, sample.After)
	return err
}
