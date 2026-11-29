package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

// LiveEdgeContext is current backend state. A saved button observation has no
// authority to act on a subsequent hold.
type LiveEdgeContext struct {
	EntryOnly     bool   `json:"-"`
	HasNote       bool   `json:"next_note_present,omitempty"`
	NoteText      string `json:"quoted_note_for_next_press,omitempty"`
	State         string `json:"state"`
	Pace          int    `json:"holding_pace,omitempty"`
	Previous      int    `json:"previous_pace,omitempty"`
	Minimum       int    `json:"minimum_pace,omitempty"`
	Maximum       int    `json:"maximum_pace,omitempty"`
	Automatic     bool   `json:"automatic_return"`
	AutopilotHold bool   `json:"autopilot_chose_this_hold,omitempty"`
	Remaining     int    `json:"seconds_remaining,omitempty"`
	TempoOnly     bool   `json:"motor_tempo,omitempty"`
	NextFeedback  bool   `json:"next_press_feedback_available"`
}

// EdgeInstruction describes the current hold action and an independent,
// one-use instruction tied to words in this user's message.
type EdgeInstruction struct {
	Choice   string `json:"choice"`
	Pace     int    `json:"pace"`
	Future   string `json:"future"`
	NextPace int    `json:"next_pace"`
	Quote    string `json:"quote"`
}

// UnmarshalJSON requires all five fields even for prompt-only dialects,
// including the explicit zero/empty inactive fields.
func (d *EdgeInstruction) UnmarshalJSON(data []byte) error {
	var fields struct {
		Choice *string `json:"choice"`
		Pace   *int    `json:"pace"`
		Future *string `json:"future"`
		Next   *int    `json:"next_pace"`
		Quote  *string `json:"quote"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fields); err != nil {
		return err
	}
	if fields.Choice == nil || fields.Pace == nil || fields.Future == nil || fields.Next == nil || fields.Quote == nil {
		return errors.New("missing required Edge decision fields")
	}
	*d = EdgeInstruction{Choice: *fields.Choice, Pace: *fields.Pace, Future: *fields.Future, NextPace: *fields.Next, Quote: *fields.Quote}
	return nil
}

const liveEdgeGuide = `The live Edge snapshot below is authoritative. Return one object with edge and answer. In answer use the complete normal conversation contract. Interpret the whole current user turn, tense, negation and its conversational antecedent.
In a moving Edge hold, choose keep for ordinary talk, readback or future-only feedback; tune for an explicit change to this holding pace; stay for a request to keep holding until manual Return; return_previous only for an explicit return to the previous movement; replace only when explicitly leaving Edge for new motion. An unclear correction calls for clarify and one short question while holding. A question preserves the remaining countdown. For an explicit request to hold completely still or pause temporarily, choose hold_still while motion is running. In still, choose resume_paused only for an explicit request to resume that paused layer. Still over a moving hold resumes the moving hold manually. A speed nudge alone never restarts motion. In ordinary motion, moving_hold invokes Edge. In a transition or unavailable state, leave Edge controls alone. Once the hold has ended, choose ordinary for normal chat and movement, including a fresh "faster". Historical mentions never authorize movement.
For moving_hold, hold_still, resume_paused, clear_note, keep, clarify, stay, tune or return_previous, the ordinary answer carries NO motion, edits or side outputs. Only tune carries a current integer pace within the printed bounds. Use zero otherwise. Replace carries the new ordinary movement. Stop takes precedence: choose stop AND the ordinary stop action when the person directs motion to stop entirely. A reversible still hold uses hold_still. A negative assessment, an adverb, a quotation, a hypothetical or a future condition alone is no such instruction. Never interpret an incomplete "still not" as a request for stillness.
Independently classify an explicit next-press instruction by its aspect. A bare report that the last hold felt too close is reaction; keep it in the person's words and leave the particular change to the next planner. Never turn a live-only change into future feedback. When future is not none, quote a short exact excerpt of the latest user message about the next press. For a requested next holding pace choose next_pace in 1..100; the next press fits it to its actual state. Use zero for other aspects, and an empty quote for none. An explicit request to remove the next note uses clear_note with future none. If several details apply next time, quote them together; use holding_pace when entry pace is among them. Notes are for one press. If next_press_feedback_available is false, use none and do not promise a change. Speak naturally; do not recite field names.`

func (s Service) completeEdgeChat(ctx context.Context, request Request, emit func(StreamEvent) error) (Result, error) {
	scope := s.EdgeHold
	p := &edgeTurnProvider{Provider: s.Provider, state: scope, objectRoot: s.capabilities().ActionSchemaObjectRoot}
	s.EdgeHold = nil
	s.Provider = p
	s.SingleAttempt = true
	s.HostedResponseRepair = false
	result, err := s.completeOrdinaryChat(ctx, request, emit)
	if err != nil {
		return result, err
	}
	if p.decision == nil || result.Malformed || result.SemanticFallback {
		return Result{}, errors.New("no validated Edge decision")
	}
	if err = p.decision.validate(scope, request.Message, result.Response.Motion); err != nil {
		return Result{Malformed: true, InitialMalformed: true, MalformedError: err.Error()}, err
	}
	result.Edge = p.decision
	return result, nil
}

func (d *EdgeInstruction) validate(s *LiveEdgeContext, message string, m *MotionCommand) error {
	if !d.acceptsMotion(s, m) || !d.acceptsPace(s) {
		return errors.New("the Edge decision disagrees with current state or motion")
	}
	return d.validateNote(s.NextFeedback, message)
}

func (d *EdgeInstruction) acceptsPace(s *LiveEdgeContext) bool {
	if d.Choice == "tune" {
		return d.Pace >= s.Minimum && d.Pace <= s.Maximum
	}
	return d.Pace == 0
}

func (d *EdgeInstruction) acceptsMotion(s *LiveEdgeContext, m *MotionCommand) bool {
	action := "none"
	extra := false
	if m != nil {
		if m.Action != "" {
			action = m.Action
		}
		extra = m.Tempo != nil || m.AirSteps != nil || m.Vibration != nil || m.VibrationLevel != nil
	}
	switch d.Choice {
	case "stop":
		return action == MotionActionStop && !extra
	case "ordinary":
		return s.State == "ordinary" && action != MotionActionStop
	case "replace":
		if s.State != "moving" || action == MotionActionStop {
			return false
		}
		return action == MotionActionStart || action == MotionActionUpdate || action == MotionActionTarget || m != nil && m.Tempo != nil
	default:
		return action == MotionActionNone && !extra && d.acceptsControl(s)
	}
}

func (d *EdgeInstruction) acceptsControl(s *LiveEdgeContext) bool {
	switch d.Choice {
	case "moving_hold":
		return s.State == "ordinary"
	case "hold_still":
		return s.State == "ordinary" || s.State == "moving"
	case "resume_paused":
		return s.State == "still"
	case "clear_note":
		return s.HasNote && d.Future == "none"
	case "keep", "clarify":
		return true
	case "stay", "return_previous", "tune":
		return s.State == "moving"
	}
	return false
}

func (d *EdgeInstruction) validateNote(available bool, message string) error {
	switch d.Future {
	case "none":
		if d.NextPace != 0 || d.Quote != "" {
			return errors.New("unexpected future Edge instruction")
		}
	case "holding_pace", "duration", "return_pace", "reaction":
		d.Quote = strings.TrimSpace(d.Quote)
		if !available || d.Choice == "stop" || len(d.Quote) == 0 || len(d.Quote) > 384 || !strings.Contains(message, d.Quote) {
			return errors.New("next Edge note requires a short quote from this turn")
		}
		if d.Future == "holding_pace" && (d.NextPace < 1 || d.NextPace > 100) || d.Future != "holding_pace" && d.NextPace != 0 {
			return errors.New("invalid next holding pace")
		}
	default:
		return errors.New("unknown next Edge instruction")
	}
	return nil
}

type edgeTurnProvider struct {
	llm.Provider
	state         *LiveEdgeContext
	decision      *EdgeInstruction
	dynamicAnswer bool
	objectRoot    bool
}

const liveEdgeChoices = `["keep","clarify","stay","tune","return_previous","replace","ordinary","stop","moving_hold","hold_still","resume_paused","clear_note"]`
const edgeTextAnswer = `{"type":"object","properties":{"reply":{"type":"string","minLength":1},"new_mood":{"type":"string"}},"required":["reply"],"additionalProperties":false}`
const edgePaceAnswer = `{"type":"object","properties":{"reply":{"type":"string","minLength":1},"motion":{"type":"object","properties":{"action":{"type":"string","const":"update"},"speed_percent":{"type":"integer","minimum":1,"maximum":100}},"required":["action","speed_percent"],"additionalProperties":false}},"required":["reply","motion"],"additionalProperties":false}`
const edgeStopAnswer = `{"type":"object","properties":{"reply":{"type":"string","minLength":1},"motion":{"type":"object","properties":{"action":{"type":"string","const":"stop"}},"required":["action"],"additionalProperties":false}},"required":["reply","motion"],"additionalProperties":false}`
const nativeDynamicJSON = `{"type":"string","minLength":2}`

func edgeEnvelope(choices string, answer json.RawMessage, answerKey string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"edge":{"type":"object","properties":{"choice":{"type":"string","enum":%s},"pace":{"type":"integer","minimum":0,"maximum":100},"future":{"type":"string","enum":["none","holding_pace","duration","return_pace","reaction"]},"next_pace":{"type":"integer","minimum":0,"maximum":100},"quote":{"type":"string","maxLength":384}},"required":["choice","pace","future","next_pace","quote"],"additionalProperties":false},%q:%s},"required":["edge",%q],"additionalProperties":false}`, choices, answerKey, answer, answerKey))
}

// Dynamic chat has no native grammar. Matching the answer shape to its
// action prevents an old speed from being copied into a Pause or Edge now.
func dynamicEdgeEnvelope(scope *LiveEdgeContext, history bool, objectRoot bool) json.RawMessage {
	text := json.RawMessage(edgeTextAnswer)
	if history {
		text = withHistoryLookupSchema(text, false, objectRoot)
	}
	controls := []string{"keep", "clarify"}
	for _, name := range []string{"stay", "tune", "return_previous", "moving_hold", "hold_still", "resume_paused", "clear_note"} {
		d := EdgeInstruction{Choice: name, Future: "none"}
		if d.acceptsControl(scope) {
			controls = append(controls, name)
		}
	}
	choices, _ := json.Marshal(controls)
	others := []json.RawMessage{edgeEnvelope(`["stop"]`, json.RawMessage(edgeStopAnswer), "response")}
	switch scope.State {
	case "ordinary":
		answer := withResponseChoices(text, false, json.RawMessage(edgePaceAnswer), json.RawMessage(nativeDynamicJSON))
		others = append(others, edgeEnvelope(`["ordinary"]`, answer, "response"))
	case "moving":
		answer := withResponseChoices(json.RawMessage(edgePaceAnswer), false, json.RawMessage(nativeDynamicJSON))
		others = append(others, edgeEnvelope(`["replace"]`, answer, "response"))
	}
	return withResponseChoices(edgeEnvelope(string(choices), text, "response"), objectRoot, others...)
}

func (p *edgeTurnProvider) StreamChat(ctx context.Context, r llm.ChatRequest, delta func(string) error) (string, error) {
	// Archive answers have a separate text-only contract. The original lookup
	// already selected keep and cannot smuggle motion through a retrieved row.
	if r.HistoryStage == llm.HistoryAnswer {
		return p.Provider.StreamChat(ctx, r, delta)
	}
	if p.decision != nil || len(r.Messages) == 0 {
		return "", errors.New("missing Edge chat contract")
	}
	snapshot, _ := json.Marshal(p.state)
	r.Messages = append([]llm.Message(nil), r.Messages...)
	p.dynamicAnswer = len(r.JSONSchema) == 0
	guide := liveEdgeGuide
	if p.dynamicAnswer {
		guide = strings.NewReplacer("edge and answer", "edge and response", "In answer", "In response", "ordinary answer", "ordinary response").Replace(guide)
	}
	r.Messages[0].Content += "\n" + guide + "\nThe button named Edge now starts the moving hold. Pause requests reversible complete stillness. If already paused, acknowledge another Pause with keep. Emergency Stop ends the session. If autopilot_chose_this_hold is true, Autopilot initiated it.\nLive Edge snapshot: " + string(snapshot)
	if p.dynamicAnswer {
		r.Messages[0].Content += ` Decide edge first; its matching conversational answer goes in response. “Make this hold gentler” and “edge a little faster” both choose tune with a nearby new holding pace. When the person requests a change to this hold, keep them in it. Only an explicit change away from the hold may choose replace. For a live hold control, put {"reply":"what you say"} in response. For ordinary or replace with a new running pace, put {"reply":"what you say","motion":{"action":"update","speed_percent":N}} in response. Set N to the requested pace. A replacement requires the actual motion command. For more complex ordinary motion use the complete native JSON response as a JSON string. For a saved history lookup, choose the lookup object. Always include edge and response.`
		r.JSONSchema = dynamicEdgeEnvelope(p.state, r.HistoryStage == llm.HistoryChoice, p.objectRoot)
	} else {
		r.JSONSchema = edgeEnvelope(liveEdgeChoices, r.JSONSchema, "answer")
	}
	raw, err := p.Provider.StreamChat(ctx, r, func(string) error { return ctx.Err() })
	if err != nil {
		return "", err
	}
	var out struct {
		Edge     *EdgeInstruction `json:"edge"`
		Answer   json.RawMessage  `json:"answer"`
		Response json.RawMessage  `json:"response"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil || dec.Decode(new(any)) != io.EOF || out.Edge == nil {
		return "", errors.New("invalid combined Edge answer")
	}
	if p.dynamicAnswer {
		out.Answer, out.Response = out.Response, out.Answer
	}
	if len(out.Answer) == 0 || len(out.Response) != 0 {
		return "", errors.New("invalid combined Edge answer")
	}
	p.decision = out.Edge
	answer := string(out.Answer)
	if p.dynamicAnswer && out.Answer[0] == '"' {
		if err := json.Unmarshal(out.Answer, &answer); err != nil {
			return "", err
		}
	}
	if delta != nil {
		if err = delta(answer); err != nil {
			return "", err
		}
	}
	return answer, nil
}

// An Edge control itself satisfies a live pace or pause instruction. The
// ordinary Dynamic parser would otherwise demand a second movement in answer.
func (s Service) readDynamicEdgeReply(raw string) (*Result, error) {
	p, ok := s.Provider.(*edgeTurnProvider)
	if !ok || !p.dynamicAnswer || p.decision == nil {
		return nil, nil
	}
	switch p.decision.Choice {
	case "ordinary", "replace", "stop":
		return nil, nil
	}
	response, err := decodeAssistantResponse(raw)
	if err != nil || response.Motion != nil || response.StayUnchanged != nil || strings.TrimSpace(response.Reply) == "" {
		return invalidEdgeEntry(raw, errors.New("expected a text-only answer for this Edge control"))
	}
	enforceCapabilities(&response, s.capabilities())
	if err = validateAssistantMood(&response); err != nil {
		return invalidEdgeEntry(raw, err)
	}
	return &Result{Raw: raw, Response: response}, nil
}

// During a moving hold the Advanced model explicitly chooses whether this
// message replaces the hold. Only a running target may use that decision.
func (s Service) authorizesEdgeReplacement(command MotionCommand) bool {
	p, ok := s.Provider.(*edgeTurnProvider)
	return ok && p.state.State == "moving" && p.decision != nil && p.decision.Choice == "replace" &&
		command.Action == MotionActionTarget && s.MotionContext != nil && s.MotionContext.Running && !s.MotionContext.Paused
}
