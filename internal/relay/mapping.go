package relay

import (
	"math"
	"strings"
	"time"
)

// trackedParameterIDs is the complete set of VTube Studio default input
// parameters this relay controls. Everything else stays with VTS.
var trackedParameterIDs = []string{
	"FaceAngleX", "FaceAngleY", "FaceAngleZ",
	"FacePositionX", "FacePositionY", "FacePositionZ",
	"EyeOpenLeft", "EyeOpenRight",
	"EyeLeftX", "EyeLeftY", "EyeRightX", "EyeRightY",
	"MouthOpen", "MouthSmile", "MouthX",
	"Brows", "BrowLeftY", "BrowRightY",
	"CheekPuff", "TongueOut",
}

var neutralParameterValues = []float64{
	0, 0, 0,
	0, 0, 0,
	1, 1,
	0, 0, 0, 0,
	0, 0, 0,
	0, 0, 0,
	0, 0,
}

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// wrapDegrees folds 350° to -10° so an Euler angle crossing the ±180° seam does
// not look like a 360° head movement. Values near zero keep their sign unless
// they are negative zero.
func wrapDegrees(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	v = math.Mod(v+180, 360)
	if v < 0 {
		v += 360
	}
	v -= 180
	if v == 0 {
		return 0
	}
	return v
}

func blendMap(list []BlendShape) map[string]float64 {
	m := make(map[string]float64, len(list))
	for _, item := range list {
		if item.K == "" {
			continue
		}
		m[strings.ToLower(item.K)] = item.V
	}
	return m
}

func bsValue(bs map[string]float64, key string) float64 {
	return clamp(bs[strings.ToLower(key)], 0, 1)
}

// mapTracking translates the raw VTS iOS wire fields into default VTube Studio
// input parameters. Sign conventions:
//   - Rotation.x > 0 turns the head toward screen-right -> +FaceAngleX
//   - Rotation.y < 0 looks up                            -> -Rotation.y
//   - Rotation.z < 0 tilts toward screen-right           -> -Rotation.z
//   - Position.x < 0 shifts toward screen-right          -> -Position.x
//   - EyeLeft/EyeRight .y is horizontal gaze degrees, .x is vertical
//     (positive looks down), as in VTube Studio's own iOS tracker.
//   - ARKit's *Left / *Right names are from the front-camera image; VTS uses
//     the same naming for EyeOpenLeft / EyeLeftX, so no cross-swap is needed.
//
// No VBridger-style viseme, jaw, cheek or mouth-shape solver is used.
func mapTracking(raw RawTracking) []float64 {
	bs := blendMap(raw.BlendShapes)
	out := make([]float64, len(trackedParameterIDs))

	yaw := wrapDegrees(raw.Rotation.X)
	pitch := wrapDegrees(raw.Rotation.Y)
	roll := wrapDegrees(raw.Rotation.Z)

	eyeOpenL := 1 - 1.28*bsValue(bs, "eyeBlinkLeft") + 0.24*bsValue(bs, "eyeWideLeft")
	eyeOpenR := 1 - 1.28*bsValue(bs, "eyeBlinkRight") + 0.24*bsValue(bs, "eyeWideRight")

	browL := clamp((bsValue(bs, "browOuterUpLeft")*0.65+
		bsValue(bs, "browInnerUp")*0.45-
		bsValue(bs, "browDownLeft")*1.05)*1.15, -1, 1)
	browR := clamp((bsValue(bs, "browOuterUpRight")*0.65+
		bsValue(bs, "browInnerUp")*0.45-
		bsValue(bs, "browDownRight")*1.05)*1.15, -1, 1)

	mouthSmile := (bsValue(bs, "mouthSmileLeft") + bsValue(bs, "mouthSmileRight")) / 2
	mouthX := bsValue(bs, "mouthLeft") - bsValue(bs, "mouthRight")

	values := []float64{
		clamp(yaw, -30, 30),
		clamp(-pitch, -30, 30),
		clamp(-roll, -30, 30),
		clamp(-raw.Position.X, -10, 10),
		clamp(raw.Position.Y, -10, 10),
		clamp(raw.Position.Z, -10, 10),
		clamp(eyeOpenL, 0, 1),
		clamp(eyeOpenR, 0, 1),
		clamp(raw.EyeLeft.Y/22, -1, 1),
		clamp(-raw.EyeLeft.X/18, -1, 1),
		clamp(raw.EyeRight.Y/22, -1, 1),
		clamp(-raw.EyeRight.X/18, -1, 1),
		clamp(bsValue(bs, "jawOpen"), 0, 1),
		clamp(mouthSmile, 0, 1),
		clamp(mouthX, -1, 1),
		clamp((browL+browR)/2, -1, 1),
		browL,
		browR,
		bsValue(bs, "cheekPuff"),
		bsValue(bs, "tongueOut"),
	}
	copy(out, values)
	return out
}

func neutralValues() []float64 {
	out := make([]float64, len(neutralParameterValues))
	copy(out, neutralParameterValues)
	return out
}

func valuesToParams(values []float64) []ParamValue {
	out := make([]ParamValue, len(trackedParameterIDs))
	for i, id := range trackedParameterIDs {
		v := 0.0
		if i < len(values) {
			v = values[i]
		}
		out[i] = ParamValue{ID: id, Value: round5(v)}
	}
	return out
}

func paramValues(frame Frame) map[string]float64 {
	m := make(map[string]float64, len(frame.Values))
	for _, p := range frame.Values {
		m[p.ID] = p.Value
	}
	return m
}

func round5(v float64) float64 {
	return math.Round(v*1e5) / 1e5
}

// Processor applies exponential smoothing to mapped targets. Smoothing is
// expressed per 60 Hz sample, then corrected for the real inter-packet gap so a
// 30 fps source and a 60 fps source feel the same. A long pause or a face-lost
// transition snaps on the next face instead of visibly catching up from stale
// values.
type Processor struct {
	smoothing float64
	values    []float64
	ready     bool
	last      time.Time
}

func NewProcessor(smoothing float64) *Processor {
	return &Processor{
		smoothing: clamp(smoothing, MinSmoothing, MaxSmoothing),
		values:    neutralValues(),
	}
}

func (p *Processor) Reset() {
	p.ready = false
	p.last = time.Time{}
	copy(p.values, neutralParameterValues)
}

func (p *Processor) Process(raw RawTracking, now time.Time) Frame {
	if !raw.FaceFound {
		p.Reset()
		return Frame{FaceFound: false, Values: valuesToParams(neutralValues())}
	}

	target := mapTracking(raw)
	if p.ready && now.Sub(p.last) > 300*time.Millisecond {
		// After a visible data gap, start from the fresh target. This avoids a
		// big animated jump when tracking resumes.
		p.ready = false
	}
	if !p.ready {
		copy(p.values, target)
		p.ready = true
	} else {
		dt := now.Sub(p.last)
		if dt < time.Second/240 {
			dt = time.Second / 240
		}
		if dt > 250*time.Millisecond {
			dt = 250 * time.Millisecond
		}
		alpha := 1.0
		if p.smoothing > 0 {
			alpha = 1 - math.Pow(p.smoothing, dt.Seconds()*60)
		}
		alpha = clamp(alpha, 0, 1)
		for i := range p.values {
			p.values[i] += alpha * (target[i] - p.values[i])
		}
	}
	p.last = now
	return Frame{FaceFound: true, Values: valuesToParams(p.values)}
}
