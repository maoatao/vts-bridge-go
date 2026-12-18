package relay

import (
	"math"
	"testing"
	"time"
)

func shapeList(values map[string]float64) []BlendShape {
	out := make([]BlendShape, 0, len(values))
	for k, v := range values {
		out = append(out, BlendShape{K: k, V: v})
	}
	return out
}

func paramMap(values []float64) map[string]float64 {
	m := make(map[string]float64, len(values))
	for i, id := range trackedParameterIDs {
		m[id] = values[i]
	}
	return m
}

func TestTrackedParameterCount(t *testing.T) {
	if len(trackedParameterIDs) != 20 {
		t.Fatalf("tracked parameter count = %d, want 20", len(trackedParameterIDs))
	}
	if len(neutralParameterValues) != len(trackedParameterIDs) {
		t.Fatalf("neutral values count = %d, want %d", len(neutralParameterValues), len(trackedParameterIDs))
	}
	seen := map[string]bool{}
	for _, id := range trackedParameterIDs {
		if seen[id] {
			t.Fatalf("duplicate parameter ID %q", id)
		}
		seen[id] = true
	}
}

func TestMapTrackingSignsAndValues(t *testing.T) {
	raw := RawTracking{
		FaceFound: true,
		Rotation:  Vec3{X: 20, Y: -15, Z: -10},
		Position:  Vec3{X: -2, Y: 0.5, Z: 0.25},
		EyeLeft:   Vec3{X: -9, Y: 11},
		EyeRight:  Vec3{X: 9, Y: -11},
		BlendShapes: shapeList(map[string]float64{
			"eyeBlinkLeft":     0.9,
			"eyeBlinkRight":    0,
			"jawOpen":          0.6,
			"mouthSmileLeft":   0.8,
			"mouthSmileRight":  0.6,
			"mouthLeft":        0.7,
			"mouthRight":       0.2,
			"browInnerUp":      0.4,
			"browOuterUpLeft":  0.5,
			"browOuterUpRight": 0.3,
			"browDownLeft":     0.1,
			"browDownRight":    0.2,
			"cheekPuff":        0.25,
			"tongueOut":        0.3,
		}),
	}
	got := paramMap(mapTracking(raw))

	want := map[string]float64{
		"FaceAngleX":    20,
		"FaceAngleY":    15,
		"FaceAngleZ":    10,
		"FacePositionX": 2,
		"FacePositionY": 0.5,
		"FacePositionZ": 0.25,
		"EyeOpenLeft":   0,
		"EyeOpenRight":  1,
		"EyeLeftX":      0.5,
		"EyeLeftY":      0.5,
		"EyeRightX":     -0.5,
		"EyeRightY":     -0.5,
		"MouthOpen":     0.6,
		"MouthSmile":    0.7,
		"MouthX":        0.5,
		"BrowLeftY":     0.46,
		"BrowRightY":    0.18975,
		"Brows":         (0.46 + 0.18975) / 2,
		"CheekPuff":     0.25,
		"TongueOut":     0.3,
	}
	for id, exp := range want {
		if diff := math.Abs(got[id] - exp); diff > 1e-9 {
			t.Errorf("%s = %v, want %v", id, got[id], exp)
		}
	}
}

func TestMapTrackingWrapsAnglesAndClamps(t *testing.T) {
	raw := RawTracking{FaceFound: true, Rotation: Vec3{X: 350, Y: 190, Z: -350}}
	got := paramMap(mapTracking(raw))
	if got["FaceAngleX"] != -10 {
		t.Errorf("FaceAngleX = %v, want -10 after 350° wrap", got["FaceAngleX"])
	}
	if got["FaceAngleY"] != 30 {
		t.Errorf("FaceAngleY = %v, want 30 (clamped)", got["FaceAngleY"])
	}
	if got["FaceAngleZ"] != -10 {
		t.Errorf("FaceAngleZ = %v, want -10 after -350° wrap", got["FaceAngleZ"])
	}

	raw = RawTracking{FaceFound: true, Rotation: Vec3{X: 200, Y: 500, Z: 999}, Position: Vec3{X: -100, Y: 100, Z: -100}}
	got = paramMap(mapTracking(raw))
	if got["FaceAngleX"] != -30 || got["FaceAngleY"] != -30 || got["FaceAngleZ"] != 30 {
		t.Errorf("angles not clamped to ±30: %v %v %v", got["FaceAngleX"], got["FaceAngleY"], got["FaceAngleZ"])
	}
	if got["FacePositionX"] != 10 || got["FacePositionY"] != 10 || got["FacePositionZ"] != -10 {
		t.Errorf("positions not clamped to ±10: %v %v %v", got["FacePositionX"], got["FacePositionY"], got["FacePositionZ"])
	}
}

func TestMapTrackingUsesLowercaseBlendShapeKeys(t *testing.T) {
	raw := RawTracking{FaceFound: true, BlendShapes: []BlendShape{{K: "JAWOPEN", V: 0.42}}}
	if got := paramMap(mapTracking(raw))["MouthOpen"]; got != 0.42 {
		t.Errorf("MouthOpen with uppercase key = %v, want 0.42", got)
	}
}

func TestProcessorSnapAndSmoothing(t *testing.T) {
	p := NewProcessor(0.5)
	makeRaw := func(yaw float64, found bool) RawTracking {
		return RawTracking{FaceFound: found, Rotation: Vec3{X: yaw}}
	}
	t0 := time.Unix(1000, 0)

	first := p.Process(makeRaw(20, true), t0)
	if got := paramMap(frameValues(first))["FaceAngleX"]; got != 20 {
		t.Fatalf("first frame FaceAngleX = %v, want snap to 20", got)
	}
	second := p.Process(makeRaw(10, true), t0.Add(time.Second/60))
	if got := paramMap(frameValues(second))["FaceAngleX"]; got != 15 {
		t.Errorf("second frame FaceAngleX = %v, want 15 (alpha 0.5 at 60 Hz)", got)
	}
	third := p.Process(makeRaw(10, true), t0.Add(2*time.Second/60))
	if got := paramMap(frameValues(third))["FaceAngleX"]; got != 12.5 {
		t.Errorf("third frame FaceAngleX = %v, want 12.5", got)
	}

	// 30 fps uses the same per-second time constant: alpha = 1 - 0.5^(2).
	p2 := NewProcessor(0.5)
	_ = p2.Process(makeRaw(20, true), t0)
	slow := p2.Process(makeRaw(10, true), t0.Add(time.Second/30))
	if got := paramMap(frameValues(slow))["FaceAngleX"]; got != 12.5 {
		t.Errorf("30 fps FaceAngleX = %v, want 12.5", got)
	}

	lost := p.Process(makeRaw(0, false), t0.Add(3*time.Second/60))
	if lost.FaceFound {
		t.Error("lost frame FaceFound = true, want false")
	}
	lostParams := paramMap(frameValues(lost))
	if lostParams["FaceAngleX"] != 0 || lostParams["EyeOpenLeft"] != 1 || lostParams["EyeOpenRight"] != 1 {
		t.Errorf("lost frame did not use neutral values: %v", lostParams)
	}

	back := p.Process(makeRaw(-20, true), t0.Add(4*time.Second/60))
	if got := paramMap(frameValues(back))["FaceAngleX"]; got != -20 {
		t.Errorf("FaceAngleX after face returns = %v, want snap to -20", got)
	}

	// A >300 ms gap also snaps instead of easing from stale values.
	gap := p.Process(makeRaw(0, true), t0.Add(time.Second))
	if got := paramMap(frameValues(gap))["FaceAngleX"]; got != 0 {
		t.Errorf("FaceAngleX after gap = %v, want 0 snap", got)
	}
}

func TestProcessorZeroSmoothingFollowsTarget(t *testing.T) {
	p := NewProcessor(0)
	t0 := time.Unix(1, 0)
	_ = p.Process(RawTracking{FaceFound: true, Rotation: Vec3{X: 20}}, t0)
	f := p.Process(RawTracking{FaceFound: true, Rotation: Vec3{X: 5}}, t0.Add(time.Second/60))
	if got := paramMap(frameValues(f))["FaceAngleX"]; got != 5 {
		t.Errorf("zero smoothing FaceAngleX = %v, want 5", got)
	}
}

// frameValues is a test-only shorthand so assertions can keep using paramMap.
func frameValues(f Frame) []float64 {
	out := make([]float64, len(f.Values))
	for i, p := range f.Values {
		out[i] = p.Value
	}
	return out
}
