package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/frnhr/mutascope/internal/session"
)

// The tray icon is the mark of the application icon, frontend/favicon.svg: a
// ring in two halves around a dot. Here the dot has the color of the summary
// state. Without active sessions, or without readable ones, the ring is
// empty.
//
// The icon is drawn here, not loaded from image files, so that the states and
// their colors live in one place.

// iconSize is the edge of the icon in pixels. The system scales it down.
const iconSize = 64

var (
	// ringColor is readable on both light and dark menu bars.
	ringColor = color.NRGBA{R: 0x8c, G: 0x8c, B: 0x8c, A: 0xff}

	// stateColors are also defined in frontend/style.css.
	stateColors = map[string]color.NRGBA{
		string(session.StateProblem):    {R: 0xe5, G: 0x48, B: 0x4d, A: 0xff},
		string(session.StateConnecting): {R: 0xd9, G: 0x8e, B: 0x04, A: 0xff},
		string(session.StateSyncing):    {R: 0x2f, G: 0x81, B: 0xf7, A: 0xff},
		string(session.StateIdle):       {R: 0x2f, G: 0xb3, B: 0x44, A: 0xff},
	}
)

// The ring has two gaps, opposite each other. Angles are in degrees, clockwise
// from 12 o'clock.
const (
	gapCenter = 45.0
	// gapHalfWidth is from the middle of a gap to the center of the round
	// end of the ring beside it.
	gapHalfWidth = 26.0
)

// trayIcon returns the icon for a view state as a PNG.
func trayIcon(state string) []byte {
	const (
		center      = iconSize / 2.0
		ringOuter   = iconSize * 0.36
		ringInner   = iconSize * 0.27
		ringMiddle  = (ringOuter + ringInner) / 2
		endRadius   = (ringOuter - ringInner) / 2
		dotRadius   = iconSize * 0.15
		subsamples  = 4
		sampleCount = subsamples * subsamples
	)
	dotColor, hasDot := stateColors[state]

	// The four ends of the two halves of the ring are round.
	var ends [4][2]float64
	for index, degrees := range []float64{
		gapCenter - gapHalfWidth, gapCenter + gapHalfWidth,
		gapCenter + 180 - gapHalfWidth, gapCenter + 180 + gapHalfWidth,
	} {
		radians := degrees * math.Pi / 180
		ends[index] = [2]float64{ringMiddle * math.Sin(radians), -ringMiddle * math.Cos(radians)}
	}
	onRing := func(x, y float64) bool {
		distance := math.Hypot(x, y)
		if distance < ringInner || distance > ringOuter {
			return false
		}
		// The angle of the point, folded so that both gaps are at gapCenter.
		degrees := math.Mod(math.Atan2(x, -y)*180/math.Pi+360, 180)
		if math.Abs(degrees-gapCenter) >= gapHalfWidth {
			return true
		}
		for _, end := range ends {
			if math.Hypot(x-end[0], y-end[1]) <= endRadius {
				return true
			}
		}
		return false
	}

	icon := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := range iconSize {
		for x := range iconSize {
			// Sample each pixel several times for smooth edges.
			var inRing, inDot int
			for subY := range subsamples {
				for subX := range subsamples {
					sampleX := float64(x) + (float64(subX)+0.5)/subsamples - center
					sampleY := float64(y) + (float64(subY)+0.5)/subsamples - center
					switch {
					case hasDot && math.Hypot(sampleX, sampleY) <= dotRadius:
						inDot++
					case onRing(sampleX, sampleY):
						inRing++
					}
				}
			}
			switch {
			case inDot > 0:
				icon.SetNRGBA(x, y, withCoverage(dotColor, inDot, sampleCount))
			case inRing > 0:
				icon.SetNRGBA(x, y, withCoverage(ringColor, inRing, sampleCount))
			}
		}
	}

	var encoded bytes.Buffer
	// Encoding an in-memory image to an in-memory buffer cannot fail.
	if err := png.Encode(&encoded, icon); err != nil {
		panic(err)
	}
	return encoded.Bytes()
}

// withCoverage makes a color as opaque as the share of a pixel it covers.
func withCoverage(base color.NRGBA, covered, total int) color.NRGBA {
	base.A = uint8(255 * covered / total) //nolint:gosec // covered is at most total.
	return base
}
