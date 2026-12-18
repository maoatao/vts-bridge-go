package relay

import (
	"context"
	"math"
	"time"
)

var allARKitBlendShapes = []string{
	"browDownLeft", "browDownRight", "browInnerUp", "browOuterUpLeft", "browOuterUpRight",
	"cheekPuff", "cheekSquintLeft", "cheekSquintRight",
	"eyeBlinkLeft", "eyeBlinkRight",
	"eyeLookDownLeft", "eyeLookDownRight", "eyeLookInLeft", "eyeLookInRight",
	"eyeLookOutLeft", "eyeLookOutRight", "eyeLookUpLeft", "eyeLookUpRight",
	"eyeSquintLeft", "eyeSquintRight", "eyeWideLeft", "eyeWideRight",
	"jawForward", "jawLeft", "jawOpen", "jawRight",
	"mouthClose", "mouthDimpleLeft", "mouthDimpleRight", "mouthFrownLeft", "mouthFrownRight",
	"mouthFunnel", "mouthLeft", "mouthLowerDownLeft", "mouthLowerDownRight",
	"mouthPressLeft", "mouthPressRight", "mouthPucker", "mouthRight",
	"mouthRollLower", "mouthRollUpper", "mouthShrugLower", "mouthShrugUpper",
	"mouthSmileLeft", "mouthSmileRight", "mouthStretchLeft", "mouthStretchRight",
	"mouthUpperUpLeft", "mouthUpperUpRight",
	"noseSneerLeft", "noseSneerRight", "tongueOut",
}

// simulatedTracking generates a deterministic, face-like stream. It is shared
// by the in-app simulator and cmd/sim so both local test paths exercise the
// same payload shape as the real iPhone (including all 52 ARKit channels).
func simulatedTracking(t float64, timestampMS int64) RawTracking {
	blink := func(offset, period float64) float64 {
		phase := math.Mod(t+offset, period)
		if phase > 0.18 {
			return 0
		}
		x := (phase - 0.09) / 0.045
		return 0.96 * math.Exp(-0.5*x*x)
	}
	clip01 := func(v float64) float64 { return clamp(v, 0, 1) }

	smile := clip01(0.56 + 0.27*math.Sin(0.55*t))
	blinkL := clip01(blink(0.0, 3.8) + 0.08*math.Sin(0.3*t) + 0.02)
	blinkR := clip01(blink(0.04, 4.6) + 0.08*math.Sin(0.3*t+0.9) + 0.02)
	// A gentle periodic wink makes the left/right eye channels easy to verify.
	winkL := blink(2.1, 7.3)
	if winkL > 0.05 {
		blinkL = clip01(blinkL + 0.8*winkL)
	}
	browInner := clip01(0.36 + 0.22*math.Sin(0.8*t+0.4))
	browOuterL := clip01(0.28 + 0.2*math.Sin(0.65*t+1.1))
	browOuterR := clip01(0.28 + 0.2*math.Sin(0.65*t+1.4))
	browDownL := clip01(0.08 + 0.07*math.Sin(0.9*t))
	browDownR := clip01(0.08 + 0.07*math.Sin(0.9*t+0.6))

	v := map[string]float64{
		"browInnerUp":      browInner,
		"browOuterUpLeft":  browOuterL,
		"browOuterUpRight": browOuterR,
		"browDownLeft":     browDownL,
		"browDownRight":    browDownR,
		"cheekPuff":        clip01(0.14 + 0.11*math.Sin(0.4*t+0.3)),
		"cheekSquintLeft":  clip01(0.25 * smile),
		"cheekSquintRight": clip01(0.25 * smile),
		"eyeBlinkLeft":     blinkL,
		"eyeBlinkRight":    blinkR,
		"eyeWideLeft":      clip01(0.08 + 0.06*math.Sin(0.5*t+0.2)),
		"eyeWideRight":     clip01(0.08 + 0.06*math.Sin(0.5*t+0.5)),
		"eyeSquintLeft":    clip01(0.12 + 0.08*smile),
		"eyeSquintRight":   clip01(0.12 + 0.08*smile),
		"jawOpen":          clip01(0.46 + 0.36*math.Sin(2.3*t) + 0.12*math.Sin(5.7*t+0.4)),
		"jawForward":       clip01(0.05 + 0.03*math.Sin(0.4*t)),
		"mouthClose":       clip01(0.10 + 0.08*math.Sin(1.3*t+0.2)),
		"mouthSmileLeft":   smile,
		"mouthSmileRight":  smile,
		"mouthLeft":        clip01(0.52*smile + 0.18*math.Sin(1.1*t+0.3)),
		"mouthRight":       clip01(0.52*smile - 0.18*math.Sin(1.1*t+0.3)),
		"mouthFunnel":      clip01(0.10 + 0.07*math.Sin(0.7*t)),
		"mouthPucker":      clip01(0.08 + 0.06*math.Sin(0.6*t+0.8)),
		"mouthFrownLeft":   clip01(0.03 + 0.03*math.Sin(0.5*t)),
		"mouthFrownRight":  clip01(0.03 + 0.03*math.Sin(0.5*t+0.4)),
		"mouthDimpleLeft":  clip01(0.25 * smile),
		"mouthDimpleRight": clip01(0.25 * smile),
		"mouthShrugUpper":  clip01(0.12 + 0.06*math.Sin(0.9*t)),
		"mouthShrugLower":  clip01(0.08 + 0.05*math.Sin(0.9*t+0.5)),
		"mouthRollUpper":   clip01(0.05 + 0.04*math.Sin(0.4*t)),
		"mouthRollLower":   clip01(0.05 + 0.04*math.Sin(0.4*t+0.4)),
		"noseSneerLeft":    clip01(0.05 + 0.03*math.Sin(0.7*t)),
		"noseSneerRight":   clip01(0.05 + 0.03*math.Sin(0.7*t+0.3)),
		"tongueOut":        clip01(0.12 * (0.5 + 0.5*math.Sin(0.9*t-1.1))),
	}
	shapes := make([]BlendShape, 0, len(allARKitBlendShapes))
	for _, name := range allARKitBlendShapes {
		shapes = append(shapes, BlendShape{K: name, V: round5(v[name])})
	}

	yaw := 17 * math.Sin(0.75*t)
	pitch := 10 * math.Sin(0.5*t+0.7)
	roll := 6 * math.Sin(0.35*t+1.4)
	return RawTracking{
		Timestamp: timestampMS,
		Hotkey:    -1,
		FaceFound: true,
		// Raw y is negative when looking up and raw z is negative when tilting
		// toward screen-right; the mapping negates both for VTS.
		Rotation: Vec3{X: round5(yaw), Y: round5(-pitch), Z: round5(-roll)},
		Position: Vec3{
			X: round5(-1.8 * math.Sin(0.4*t)),
			Y: round5(0.9 * math.Sin(0.33*t+0.6)),
			Z: round5(0.15 * math.Sin(0.2*t+0.9)),
		},
		BlendShapes: shapes,
		EyeLeft: Vec3{
			X: round5(-12 * math.Sin(0.9*t)),
			Y: round5(14 * math.Sin(0.7*t)),
			Z: 0,
		},
		EyeRight: Vec3{
			X: round5(-12 * math.Sin(0.9*t+0.12)),
			Y: round5(14 * math.Sin(0.7*t-0.1)),
			Z: 0,
		},
	}
}

// SimulatedTracking exposes the same deterministic generator to cmd/sim, which
// impersonates an iPhone at the UDP layer for end-to-end local testing.
func SimulatedTracking(t float64, timestampMS int64) RawTracking {
	return simulatedTracking(t, timestampMS)
}

func (b *Bridge) simLoop(ctx context.Context) {
	defer b.simWG.Done()
	started := b.now()
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := b.now()
			b.ingest(simulatedTracking(now.Sub(started).Seconds(), now.UnixMilli()), "simulator", "内置模拟器", now)
		}
	}
}
