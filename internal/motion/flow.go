package motion

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// FlowSpec describes semantic motion content: a continuous layered field or
// an explicitly selected generated-stroke grammar. All compile through the
// shared plan, safety fitter and sampler; values are never wire points.
type FlowSpec struct {
	Gesture *GestureSpec `json:"gesture,omitempty"`
	// Phrase is an explicitly counted stroke motif inside Layered mode.
	Phrase          *FlowPhrase      `json:"phrase,omitempty"`
	DirectionalPace *DirectionalPace `json:"directional_pace,omitempty"`
	// Strokes is an LLM Lab experiment; see StrokeSpec.
	Strokes *StrokeSpec `json:"strokes,omitempty"`
	// Freestyle is one window of the Freestyle mode's generated stream.
	Freestyle            *FreestyleSpec `json:"freestyle,omitempty"`
	MinPercent           int            `json:"min_percent"`
	MaxPercent           int            `json:"max_percent"`
	SpeedPercent         int            `json:"speed_percent"`
	RangeFloorPercent    int            `json:"range_floor_percent"`
	RangeCeilingPercent  int            `json:"range_ceiling_percent,omitempty"`
	AnchorPercent        int            `json:"anchor_percent"`
	MemoryCycles         int            `json:"memory_cycles"`
	PaceVariationPercent int            `json:"pace_variation_percent"`
	// PaceCentered lets base pace variation breathe around the selected speed,
	// inside the saved maximum. Scores without it keep easing only below that
	// speed, so a saved score replays exactly.
	PaceCentered bool `json:"pace_centered,omitempty"`
	// paceRoom is how far centered variation may rise while a score compiles,
	// as a ratio of travel rates; zero leaves no room. It is never part of a
	// score, so it cannot make two equal scores differ.
	paceRoom            float64
	VariationMode       string      `json:"variation_mode,omitempty"`
	TurnSoftnessPercent int         `json:"turn_softness_percent,omitempty"`
	CadenceHoldPercent  int         `json:"cadence_hold_percent,omitempty"`
	Seed                uint32      `json:"seed"`
	LoopCycles          int         `json:"loop_cycles,omitempty"`
	Steps               []FlowStep  `json:"steps,omitempty"`
	Layers              []FlowLayer `json:"layers,omitempty"`
}

// IsLayered reports whether the active score uses a layered field or counted phrase.
func (s *FlowSpec) IsLayered() bool {
	return s != nil && s.Gesture == nil && s.Strokes == nil && s.Freestyle == nil && len(s.Steps) == 0
}

// FlowStep is a section of one continuous score, not a separate motion run.
type FlowStep struct {
	MinPercent   int `json:"min_percent"`
	MaxPercent   int `json:"max_percent"`
	SpeedPercent int `json:"speed_percent"`
	Cycles       int `json:"cycles"`
}

// FlowLayer modulates an axis of the carrier; positions are never added or
// clipped. Convex envelopes keep all combinations inside the requested band.
type FlowLayer struct {
	Axis          string `json:"axis"`
	AmountPercent int    `json:"amount_percent"`
	PeriodCycles  int    `json:"period_cycles"`
	PhasePercent  int    `json:"phase_percent"`
	Shape         string `json:"shape,omitempty"`
	// LowRatePercent optionally widens a pace layer's contrast. It is a
	// fraction of the base travel rate, not a selected speed or device command.
	// Zero keeps the historical half-rate envelope for existing/local scores.
	LowRatePercent int `json:"low_rate_percent,omitempty"`
	// Inverted reverses an envelope exactly, including unequal alternation
	// dwells; a half-period phase shift is equivalent only for a simple wave.
	Inverted bool `json:"inverted,omitempty"`
}

// DefaultFlowSpec supplies a reproducible starting comparison.
func DefaultFlowSpec() FlowSpec {
	return FlowSpec{MinPercent: 5, MaxPercent: 95, SpeedPercent: 25,
		RangeFloorPercent: 25, AnchorPercent: 0, MemoryCycles: 8,
		PaceVariationPercent: 10, Seed: 17}
}

// Validate rejects ambiguous or out-of-bounds scores rather than silently
// clipping model output. Physical speed limits remain backend authoritative.
func (s FlowSpec) Validate(settings config.MotionSettings) error {
	if err := s.validatePhrase(); err != nil {
		return err
	}
	if err := s.validateGesture(); err != nil {
		return err
	}
	if err := s.validateStrokes(); err != nil {
		return err
	}
	if err := s.validateFreestyle(settings); err != nil {
		return err
	}
	if err := s.validateControls(settings); err != nil {
		return err
	}
	if err := s.validateSteps(settings); err != nil {
		return err
	}
	return s.validateLayers()
}

func (s FlowSpec) validateControls(settings config.MotionSettings) error {
	// Report the resolved field, including the result of relative edits. An
	// undifferentiated bounds error made repair repeat a negative anchor after
	// recall because every value in the emitted delta looked individually valid.
	for _, field := range []struct {
		name           string
		value, low, hi int
	}{
		{"min_percent", s.MinPercent, 0, 90},
		{"max_percent", s.MaxPercent, s.MinPercent + 10, 100},
		{"range_floor_percent", s.RangeFloorPercent, 10, s.MaxPercent - s.MinPercent},
		{"anchor_percent", s.AnchorPercent, 0, 100},
		{"memory_cycles", s.MemoryCycles, 2, 32},
		{"pace_variation_percent", s.PaceVariationPercent, 0, 40},
	} {
		if field.value < field.low || field.value > field.hi {
			if field.name == "range_floor_percent" {
				return fmt.Errorf("%w resolves to %d; must be within %d..%d", ErrFlowRangeFloor, field.value, field.low, field.hi)
			}
			return fmt.Errorf("flow %s resolves to %d; must be within %d..%d", field.name, field.value, field.low, field.hi)
		}
	}
	if s.Seed == 0 {
		return errors.New("flow seed must be nonzero")
	}
	if len(s.Steps) > 4 || len(s.Layers) > 3 {
		return errors.New("flow supports at most four steps and three layers")
	}
	settings = normalizeMotionSettings(settings)
	if s.SpeedPercent < settings.SpeedMinPercent || s.SpeedPercent > settings.SpeedMaxPercent {
		return errors.New("flow speed must stay inside the saved speed limits")
	}
	return s.validateOptionalControls()
}

// These errors identify an invalid stroke-width envelope. The caller can
// request a new proposal without weakening validation.
var (
	ErrFlowRangeFloor   = errors.New("flow range_floor_percent")
	ErrFlowRangeCeiling = errors.New("flow range ceiling must be zero for the outer width or between the floor and outer width")
)

func (s FlowSpec) validateOptionalControls() error {
	if err := s.validateDirectionalPace(); err != nil {
		return err
	}
	if err := s.validateExperiments(); err != nil {
		return err
	}
	if s.RangeCeilingPercent != 0 && (s.RangeCeilingPercent < s.RangeFloorPercent || s.RangeCeilingPercent > s.MaxPercent-s.MinPercent) {
		return ErrFlowRangeCeiling
	}
	if s.LoopCycles != 0 && (s.LoopCycles < 4 || s.LoopCycles > 64) {
		return errors.New("flow loop cycles must be zero for the default or 4–64")
	}
	return nil
}

func (s FlowSpec) validateSteps(settings config.MotionSettings) error {
	settings = normalizeMotionSettings(settings)
	for _, step := range s.Steps {
		if step.MinPercent < 0 || step.MaxPercent > 100 || step.MaxPercent-step.MinPercent < 10 ||
			step.Cycles < 2 || step.Cycles > 12 || step.SpeedPercent < settings.SpeedMinPercent || step.SpeedPercent > settings.SpeedMaxPercent {
			return errors.New("each flow step needs a valid band, 2–12 cycles and a speed inside saved limits")
		}
	}
	return nil
}

func (s FlowSpec) validateLayers() error {
	seen := make(map[string]bool)
	for _, layer := range s.Layers {
		if (layer.Axis != "range" && layer.Axis != "center" && layer.Axis != "pace") || seen[layer.Axis] ||
			layer.AmountPercent < 0 || layer.AmountPercent > 100 || layer.PeriodCycles < 2 || layer.PeriodCycles > 32 ||
			layer.PhasePercent < 0 || layer.PhasePercent > 100 ||
			layer.LowRatePercent < 0 || layer.LowRatePercent > 100 || (layer.Axis != "pace" && layer.LowRatePercent != 0) ||
			(layer.Shape != "" && layer.Shape != "wave" && layer.Shape != "drift" && layer.Shape != "alternate") {
			return errors.New("flow layers require distinct range/center/pace axes and bounded modulation")
		}
		seen[layer.Axis] = true
	}
	return nil
}

// Layered uses the same fitted kinematic envelope as the other generated
// stroke grammars, widened only above the top-speed knee (ADR 0064). Softness
// and pace modulation belong to the authored score; an additional quiet clock
// must not silently cap its requested travel rate.

// FlowTarget compiles the score once into immutable kinematic content. The
// ordinary engine owns playback, live limit changes, handoffs and Stop.
func FlowTarget(spec FlowSpec, settings config.MotionSettings) (MotionTarget, error) {
	return flowTarget(spec, settings, TargetSourceMotionLab)
}

func flowTarget(spec FlowSpec, settings config.MotionSettings, source string) (MotionTarget, error) {
	if err := spec.Validate(settings); err != nil {
		return MotionTarget{}, err
	}
	if spec.DirectionalPace != nil && spec.DirectionalPace.UpRatePercent == 100 && spec.DirectionalPace.DownRatePercent == 100 {
		spec.DirectionalPace = nil
	}
	var curve Curve
	var window *streamWindow
	var err error
	name := "Continuous flow"
	recipe, paceLimit := spec, 0
	if spec.PaceCentered && spec.PaceVariationPercent > 0 && spec.IsLayered() {
		paceLimit = normalizeMotionSettings(settings).SpeedMaxPercent
		recipe.paceRoom = referenceTravelRateForSpeed(paceLimit, settings.HandyModel) / referenceTravelRateForSpeed(spec.SpeedPercent, settings.HandyModel)
	}
	switch {
	case spec.Phrase != nil:
		curve, err = compilePhraseCurve(recipe, settings.HandyModel)
		name = "Layered phrase"
	case spec.Freestyle != nil:
		curve, window, err = compileFreestyleCurve(spec, settings.HandyModel)
		name = "Freestyle"
	case spec.Gesture != nil:
		curve, err = compileGestureCurve(spec, settings.HandyModel)
		name = "Creative v2"
	case spec.Strokes != nil:
		curve, err = compileStrokeCurve(spec, settings.HandyModel)
		name = "Stroke score"
	default:
		if source == "edge" {
			// The button supplies identical steady cycles. Fitting four into
			// the repeating curve saves work at press time. The semantic score
			// below keeps its normal loop length for later expressive edits.
			recipe.LoopCycles = 4
		}
		curve, err = compileFlowCurve(recipe, settings.HandyModel)
	}
	if err != nil {
		return MotionTarget{}, err
	}
	encoded, _ := json.Marshal(spec)
	hash := fnv.New64a()
	_, _ = hash.Write(encoded)
	if paceLimit > 0 && recipe.paceRoom < 1+float64(spec.PaceVariationPercent)/200 {
		// The saved maximum shaped this curve, so it is part of its identity.
		_, _ = fmt.Fprintf(hash, "|%d", paceLimit)
	}
	id := fmt.Sprintf("flow-%x", hash.Sum64())
	peakSpeed := spec.peakSpeedPercent()
	acceleration, jerk := topSpeedEnvelope(peakSpeed)
	content := &preparedMotion{id: id, name: name, curve: curve, stream: window,
		referenceRate: referenceTravelRateForSpeed(peakSpeed, settings.HandyModel),
		acceleration:  acceleration, jerk: jerk, paceLimit: paceLimit}
	return MotionTarget{Label: name, Source: source,
		SpeedPercent: peakSpeed, Flow: CloneFlowSpec(&spec), prepared: content}, nil
}

func (s FlowSpec) cycleCount() float64 {
	if len(s.Steps) == 0 {
		if s.LoopCycles > 0 {
			return float64(s.LoopCycles)
		}
		return 64
	}
	cycles := 0
	for _, step := range s.Steps {
		cycles += step.Cycles
	}
	return float64(cycles)
}

func flowSeptic(u float64) float64 {
	u = clampFloat(u, 0, 1)
	return u * u * u * u * (35 + u*(-84+u*(70-20*u)))
}

func (s FlowSpec) band(u float64) (float64, float64, float64, float64) {
	if len(s.Steps) == 0 {
		return float64(s.MinPercent), float64(s.MaxPercent), float64(s.SpeedPercent), float64(s.RangeFloorPercent)
	}
	u = positiveModulo(u, s.cycleCount())
	start := 0.0
	for index, step := range s.Steps {
		end := start + float64(step.Cycles)
		if u < end {
			previous := s.Steps[(index+len(s.Steps)-1)%len(s.Steps)]
			blend := flowSeptic((u - start) / 0.8)
			mix := func(a, b int) float64 { return float64(a) + (float64(b)-float64(a))*blend }
			floor := mix(min(s.RangeFloorPercent, previous.MaxPercent-previous.MinPercent), min(s.RangeFloorPercent, step.MaxPercent-step.MinPercent))
			return mix(previous.MinPercent, step.MinPercent), mix(previous.MaxPercent, step.MaxPercent), mix(previous.SpeedPercent, step.SpeedPercent), floor
		}
		start = end
	}
	return float64(s.MinPercent), float64(s.MaxPercent), float64(s.SpeedPercent), float64(s.RangeFloorPercent)
}

func positiveModulo(value, period float64) float64 {
	return value - period*math.Floor(value/period)
}

func flowWave(u, cycles, memory, phase float64) float64 {
	waves := math.Max(1, math.Round(cycles/memory))
	return math.Cos(2 * math.Pi * (u*waves/cycles + phase))
}

func (s FlowSpec) field(u float64, salt uint32) float64 {
	if s.VariationMode == "drift" {
		return s.driftField(u, salt)
	}
	seed := s.Seed ^ salt
	phase := func() float64 {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return float64(seed) / float64(math.MaxUint32)
	}
	cycles, memory := s.cycleCount(), float64(s.MemoryCycles)
	return 0.5 + 0.5*(0.5*flowWave(u, cycles, memory, phase())+
		0.3*flowWave(u, cycles, memory*1.7, phase())+0.2*flowWave(u, cycles, memory/1.6, phase()))
}

func (s FlowSpec) signal(u float64, handyModel string) (position, millisPerCycle float64) {
	position, _, millisPerCycle = s.flowState(u, handyModel)
	return position, millisPerCycle
}

// flowState evaluates the layered score at cycle position u: where the carrier
// puts the stroke, how wide the stroke window is, and the local clock.
func (s FlowSpec) flowState(u float64, handyModel string) (position, span, millisPerCycle float64) {
	position, span, speed, pace, ceiling := s.flowGeometry(u)
	return position, span, s.flowClock(span, speed, pace, ceiling, handyModel)
}

// Geometry is independent of the device clock. Extrema discovery evaluates it
// many times per compile and does not need repeated kinematic clock fits.
func (s FlowSpec) flowGeometry(u float64) (position, span, speed, pace, ceiling float64) {
	lo, hi, speed, floor := s.band(u)
	width := hi - lo
	ceiling = width
	if s.RangeCeilingPercent > 0 {
		ceiling = clampFloat(float64(s.RangeCeilingPercent), floor, width)
	}
	span = floor + (ceiling-floor)*s.field(u, 0x9e3779b9)
	anchor := float64(s.AnchorPercent) / 100
	pace = s.basePace(u)
	for _, layer := range s.Layers {
		amount := float64(layer.AmountPercent) / 100
		wave := s.layerEnvelope(u, layer)
		switch layer.Axis {
		case "range":
			if layer.Shape == "" {
				span = floor + (span-floor)*(1-amount+amount*wave)
			} else {
				span = (1-amount)*span + amount*(floor+(ceiling-floor)*wave)
			}
		case "center":
			anchor = (1-amount)*anchor + amount*wave
		case "pace":
			pace *= flowPaceFactor(layer, wave)
		}
	}
	position = lo + anchor*(width-span) + span*s.carrier(u)
	return position, span, speed, pace, ceiling
}

// basePace is the automatic drift of the travel rate. Easing only below the
// selected speed made every bit of texture cost average travel, so the default
// had been cut until long stretches ran like a metronome. A centered score
// swings by the same amount and keeps its average. No stroke asks for more
// than the saved maximum; at that maximum the drift can only ease.
func (s FlowSpec) basePace(u float64) float64 {
	variation := float64(s.PaceVariationPercent) / 100
	drift := s.field(u, 0x85ebca6b)
	if !s.PaceCentered {
		return 1 - variation + variation*drift
	}
	return math.Min(math.Max(1, s.paceRoom), 1+variation*(drift-.5))
}

func flowPaceFactor(layer FlowLayer, wave float64) float64 {
	amount := float64(layer.AmountPercent) / 100
	depth := 0.5 * amount
	if layer.LowRatePercent != 0 {
		depth = (1 - float64(layer.LowRatePercent)/100) * amount
	}
	return 1 - depth + depth*wave
}

func (s FlowSpec) flowClock(span, speed, pace, ceiling float64, handyModel string) float64 {
	// The clock compensates for span, so a short stroke does not automatically
	// become a slow stroke. Section speeds interpolate continuously as rates.
	lowerSpeed := int(math.Floor(speed))
	rate := referenceTravelRateForSpeed(lowerSpeed, handyModel)
	rate += (referenceTravelRateForSpeed(min(lowerSpeed+1, 100), handyModel) - rate) * (speed - float64(lowerSpeed))
	clockSpan := span + float64(s.CadenceHoldPercent)/100*(ceiling-span)
	// Fit the actual joined strokes once, downstream. Combining a conservative
	// cosine floor with the desired clock here, then fitting again, made even
	// neutral full strokes saturate long before the selected speed ceiling.
	return 2000 * clockSpan / (rate * pace)
}
