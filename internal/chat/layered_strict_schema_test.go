package chat

import (
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

// Strict structured-output providers (ChatGPT, OpenAI, OpenRouter and strict
// compatible servers) reject array unions and "not"/"contains". A Simple or
// Intermediate connection there keeps a schema the strict converter carries,
// and a strict reply's required nulls still parse. Local decoders keep the
// exclusions, which their grammars ignore or enforce.
func TestLayeredSchemaStaysStrictForHostedSimpleAndIntermediate(t *testing.T) {
	score := DefaultLayeredScore(30)
	state := MotionContext{Running: true, MotionMode: MotionModeLayered, Layered: &score}
	for _, tc := range []struct {
		name string
		caps Capabilities
	}{
		{"intermediate", Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true}},
		{"simple", Capabilities{Motion: true, MotionMode: MotionModeLayered, SimpleMotion: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			strict, err := llm.OpenAISchema(InteractiveResponseSchema(nil, tc.caps, &state))
			if err != nil {
				t.Fatal(err)
			}
			for _, keyword := range []string{`"not":`, `"contains":`} {
				if strings.Contains(string(strict), keyword) {
					t.Fatalf("strict schema carries %s", keyword)
				}
			}
		})
	}

	caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true}
	schema := InteractiveResponseSchema(nil, caps, &state)
	reply := `{"proposal":{"action":"update","edits":[{"controls":{"anchor_percent":null,"memory_cycles":null,"pace_variation_percent":null,"speed_percent":40,"variation_mode":null}}],"reply":"Faster."}}`
	domain, err := llm.DomainOutput(reply, schema)
	if err != nil {
		t.Fatal(err)
	}
	service := Service{Capabilities: &caps}
	if _, err := service.parseLayeredProposal(caps, domain, score, state, config.DefaultSettings().Motion, false); err != nil {
		t.Fatalf("strict Intermediate reply rejected: %v (%s)", err, domain)
	}

	local := Capabilities{Motion: true, MotionMode: MotionModeLayered, SimpleMotion: true, LocalInference: true}
	if !strings.Contains(string(InteractiveResponseSchema(nil, local, &state)), `"not":`) {
		t.Fatal("a local Simple decoder lost its exclusion")
	}
}
