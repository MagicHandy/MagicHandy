package chat

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

const edgeEntrySchema = `{"type":"object","additionalProperties":false,"properties":{"edge_action":{"type":"string","enum":["moving_hold","hold_still"]},"reply":{"type":"string","minLength":1}},"required":["edge_action","reply"]}`

const nextEdgeNoteSchema = `{"type":"object","additionalProperties":false,"properties":{"edge_action":{"type":"string","const":"next_note"},"future":{"type":"string","enum":["holding_pace","duration","return_pace","reaction"]},"next_pace":{"type":"integer","minimum":0,"maximum":100},"quote":{"type":"string","maxLength":384},"reply":{"type":"string","minLength":1}},"required":["edge_action","future","next_pace","quote","reply"]}`

// Ordinary Advanced turns keep their original dialect. Only an explicit new
// Edge/Still request needs this short alternative, in the same provider call.
func (s Service) withEdgeEntry(r llm.ChatRequest) llm.ChatRequest {
	state := s.EdgeHold
	if state == nil || !state.EntryOnly || s.TrustedMotionInput || len(r.Messages) == 0 {
		return r
	}
	r.Messages = slices.Clone(r.Messages)
	if state.State != "ordinary" {
		r.Messages[0].Content += "\nEdge and Hold still require eligible motion already playing. If the person asks for either while unavailable, explain this with no motion action."
		return r
	}
	r.Messages[0].Content += "\nThe live buttons are named Edge now and Pause. When the person asks for Edge now, edging, or a gentler moving hold now, return only {\"edge_action\":\"moving_hold\",\"reply\":\"your brief acknowledgement\"}. For Pause or a request to hold completely still, use hold_still. Pause is reversible and keeps the session. Questions, previous requests and hypothetical examples do not activate either button. A normal pace or pattern change uses the ordinary contract. Emergency Stop uses the ordinary stop action."
	r.Messages[0].Content += " A message asking for immediate relief can warrant a button even when it does not name it. Distinguish current need from a reaction to an earlier hold or an instruction for next time. Ask briefly when the intended action is unclear."
	branches := []json.RawMessage{json.RawMessage(edgeEntrySchema)}
	if state.NextFeedback {
		r.Messages[0].Content += " For an explicitly future Edge request only, use edge_action next_note with your reply, its future aspect, an exact short quote from this user message, and next_pace (1..100 only for holding_pace, otherwise 0). Current playback continues."
		branches = append(branches, json.RawMessage(nextEdgeNoteSchema))
	}
	r.JSONSchema = withResponseChoices(r.JSONSchema, s.capabilities().ActionSchemaObjectRoot, branches...)
	return r
}

func (s Service) readEdgeEntry(raw, message string, providerErr error) (*Result, error) {
	if s.EdgeHold == nil || !s.EdgeHold.EntryOnly || !strings.Contains(raw, `"edge_action"`) {
		return nil, nil
	}
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &root) == nil && root["edge_action"] == nil {
		return nil, nil
	}
	var entry struct {
		Action   string  `json:"edge_action"`
		Reply    string  `json:"reply"`
		Future   *string `json:"future"`
		NextPace *int    `json:"next_pace"`
		Quote    *string `json:"quote"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&entry) != nil || dec.Decode(new(any)) != io.EOF || providerErr != nil || s.EdgeHold.State != "ordinary" || strings.TrimSpace(entry.Reply) == "" || len(entry.Reply) > maxUserMessageBytes {
		return invalidEdgeEntry(raw, errors.New("invalid live Edge entry"))
	}
	d := &EdgeInstruction{Choice: entry.Action, Future: "none"}
	switch entry.Action {
	case "next_note":
		if entry.Future == nil || *entry.Future == "none" || entry.Quote == nil || entry.NextPace == nil {
			return invalidEdgeEntry(raw, errors.New("missing next Edge note details"))
		}
		d.Choice, d.Future, d.NextPace, d.Quote = "keep", *entry.Future, *entry.NextPace, *entry.Quote
	case "moving_hold", "hold_still":
		if len(root) != 2 {
			return invalidEdgeEntry(raw, errors.New("unexpected fields for live Edge entry"))
		}
	default:
		return invalidEdgeEntry(raw, errors.New("unknown live Edge control"))
	}
	if err := d.validate(s.EdgeHold, message, nil); err != nil {
		return invalidEdgeEntry(raw, err)
	}
	return &Result{Raw: raw, Response: AssistantResponse{Reply: entry.Reply}, Edge: d}, nil
}

func invalidEdgeEntry(raw string, err error) (*Result, error) {
	return &Result{Raw: raw, Malformed: true, InitialMalformed: true, MalformedError: err.Error()}, err
}
