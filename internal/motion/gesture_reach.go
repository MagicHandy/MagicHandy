package motion

import "math"

// A finite drift field can miss a whole part of a mixed request. Fit the
// realized widths after landing and flurry shaping, including loops that
// happen to stay entirely on one side of the nominal mix. Roaming uses its own
// changing working region. Only a fixed focus needs this coverage guarantee.
func fitMixedReach(s FlowSpec, bands []gestureBand) {
	mix := float64(s.Gesture.FocusMixPercent) / 100
	if s.Gesture.FocusRoamPercent != 0 || mix <= 0 || mix >= 1 || len(bands) < 2 {
		return
	}
	full := float64(s.MaxPercent - s.MinPercent)
	local := float64(s.Gesture.FocusWidthPercent)
	// The usual extrema of a 64-cycle drift field are near 0.1 and 0.9.
	// Require an extreme only when that much drift would reach it. A
	// mostly local score must not suddenly add a full-length sweep.
	excursion := .4 * 4 * min(mix, 1-mix)
	narrowest, widest := full, 0.
	for _, b := range bands {
		width := b.high - b.low
		narrowest, widest = min(narrowest, width), max(widest, width)
	}
	var widen, shrink float64
	if mix-excursion <= 0 {
		widen = full - widest
	}
	if mix+excursion >= 1 {
		shrink = max(0, narrowest-local)
	}
	if widest-narrowest < 1e-6 || (widen < 1e-9 && shrink < 1e-9) {
		return
	}
	// A monotone quadratic correction leaves the opposite extreme alone
	// and keeps the order of the widths and the rhythm of the seed.
	for i, b := range bands {
		width := b.high - b.low
		u := (width - narrowest) / (widest - narrowest)
		delta := widen*u*u - shrink*(1-u)*(1-u)
		if math.Abs(delta) < 1e-9 {
			continue
		}
		// Preserve the anchor within the available space. A held base or
		// tip therefore stays exact, and the outer band remains binding.
		anchor := 0.5
		if width < full {
			anchor = clampFloat((b.low-float64(s.MinPercent))/(full-width), 0, 1)
		}
		span := clampFloat(width+delta, 10, full)
		bands[i].low = float64(s.MinPercent) + (full-span)*anchor
		bands[i].high = min(float64(s.MaxPercent), bands[i].low+span)
	}
}
