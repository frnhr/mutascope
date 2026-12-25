package main

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestTrayIcon(t *testing.T) {
	transparent := color.NRGBA{}
	cases := []struct {
		state  string
		center color.NRGBA
	}{
		// The colors are written out, so that swapping two states' colors
		// fails this test. They match frontend/style.css.
		{"problem", color.NRGBA{R: 0xe5, G: 0x48, B: 0x4d, A: 0xff}},
		{"connecting", color.NRGBA{R: 0xd9, G: 0x8e, B: 0x04, A: 0xff}},
		{"syncing", color.NRGBA{R: 0x2f, G: 0x81, B: 0xf7, A: 0xff}},
		{"idle", color.NRGBA{R: 0x2f, G: 0xb3, B: 0x44, A: 0xff}},
		{"none", transparent},
		{stateUnavailable, transparent},
	}
	for _, testCase := range cases {
		t.Run(testCase.state, func(t *testing.T) {
			icon, err := png.Decode(bytes.NewReader(trayIcon(testCase.state)))
			if err != nil {
				t.Fatalf("the icon is not a PNG: %v", err)
			}
			if size := icon.Bounds().Size(); size.X != iconSize || size.Y != iconSize {
				t.Fatalf("size = %v, want %d x %d", size, iconSize, iconSize)
			}
			pixel := func(x, y int) color.NRGBA {
				return color.NRGBAModel.Convert(icon.At(x, y)).(color.NRGBA)
			}
			if got := pixel(iconSize/2, iconSize/2); got != testCase.center {
				t.Errorf("center = %v, want %v", got, testCase.center)
			}
			// A point on the ring, straight above the center.
			if got := pixel(iconSize/2, iconSize/2-20); got != ringColor {
				t.Errorf("ring = %v, want %v", got, ringColor)
			}
			if got := pixel(0, 0); got != transparent {
				t.Errorf("corner = %v, want transparent", got)
			}
			// The ring has gaps to the upper right and the lower left, and
			// none to the upper left.
			const onDiagonal = 14 // 20 pixels from the center, at 45 degrees.
			if got := pixel(iconSize/2+onDiagonal, iconSize/2-onDiagonal); got != transparent {
				t.Errorf("upper right gap = %v, want transparent", got)
			}
			if got := pixel(iconSize/2-onDiagonal, iconSize/2+onDiagonal); got != transparent {
				t.Errorf("lower left gap = %v, want transparent", got)
			}
			if got := pixel(iconSize/2-onDiagonal, iconSize/2-onDiagonal); got != ringColor {
				t.Errorf("upper left of the ring = %v, want %v", got, ringColor)
			}
		})
	}
}

// Every summary state of one or more sessions has its own icon. No sessions
// and unavailable sessions share the empty ring.
func TestTrayIconsDiffer(t *testing.T) {
	seen := map[string]string{}
	for _, state := range []string{"problem", "connecting", "syncing", "idle", stateUnavailable} {
		icon := string(trayIcon(state))
		if other, duplicate := seen[icon]; duplicate {
			t.Errorf("%q and %q have the same icon", state, other)
		}
		seen[icon] = state
	}
}
