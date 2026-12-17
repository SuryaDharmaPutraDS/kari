package termimg

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// TestSextantRuneMapping pins the Unicode layout, including the two masks
// the block skips because ▌ and ▐ already exist.
func TestSextantRuneMapping(t *testing.T) {
	cases := map[int]rune{
		0b000000: ' ',
		0b000001: '\U0001FB00', // top-left only
		0b010100: '\U0001FB13', // last code point before the ▌ gap
		0b010101: '▌',
		0b010110: '\U0001FB14', // first code point after the ▌ gap
		0b101010: '▐',
		0b101011: '\U0001FB28', // first code point after the ▐ gap
		0b111110: '\U0001FB3B', // last sextant
		0b111111: '█',
	}
	for mask, want := range cases {
		if got := sextantRune(mask); got != want {
			t.Errorf("sextantRune(%06b) = %U, want %U", mask, got, want)
		}
	}
}

// TestSextantRuneCoversBlock checks every mask maps to a distinct rune
// and the 60 non-special masks fill U+1FB00..U+1FB3B exactly.
func TestSextantRuneCoversBlock(t *testing.T) {
	seen := map[rune]int{}
	inBlock := 0
	for m := range 64 {
		r := sextantRune(m)
		if prev, dup := seen[r]; dup {
			t.Fatalf("masks %06b and %06b both map to %U", prev, m, r)
		}
		seen[r] = m
		if r >= 0x1FB00 && r <= 0x1FB3B {
			inBlock++
		}
	}
	if inBlock != 60 {
		t.Errorf("%d masks land in the sextant block, want 60", inBlock)
	}
}

// TestRenderSextantsSplitsHorizontalEdge feeds an image whose top third
// is white and the rest black: every cell must pick the top-row sextant
// (or its complement) so the edge is resolved inside the cell, which
// quadrants cannot do at that position.
func TestRenderSextantsSplitsHorizontalEdge(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	for y := range 6 {
		for x := range 4 {
			c := color.RGBA{0, 0, 0, 255}
			if y < 2 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	out := renderSextants(img, 2, 1)
	if !strings.ContainsRune(out, sextantRune(0b000011)) {
		t.Errorf("expected top-row sextant %U in output %q", sextantRune(0b000011), out)
	}
}

func TestDetectVTEPicksSextants(t *testing.T) {
	t.Setenv("VTE_VERSION", "8002")
	if !drawsSextants() {
		t.Error("VTE 0.80 should draw sextants")
	}
	t.Setenv("VTE_VERSION", "6203")
	if drawsSextants() {
		t.Error("VTE older than 0.64 should keep quadrants")
	}
	t.Setenv("VTE_VERSION", "")
	if drawsSextants() {
		t.Error("non-VTE terminals should keep quadrants")
	}
}
