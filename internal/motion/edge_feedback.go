package motion

import "math"

// EdgePaceSample records an applied user adjustment in the device's pace units.
type EdgePaceSample struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// SuggestedEdgeEntry scales recent directional adjustments to the freshly
// fitted entry. A vote at 60% has less influence at 15% than at 60%.
func SuggestedEdgeEntry(base int, newestFirst []EdgePaceSample) int {
	var relative, weightSum float64
	weight := 1.0
	for _, sample := range newestFirst {
		if sample.Before > 0 {
			relative += weight * float64(sample.After-sample.Before) / float64(sample.Before)
			weightSum += weight
		}
		weight *= 0.5
	}
	if weightSum == 0 {
		return base
	}
	return base + int(math.Round(float64(base)*0.5*relative/weightSum))
}
