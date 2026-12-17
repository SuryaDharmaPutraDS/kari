package termimg

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestStripRowsKeepsAspect(t *testing.T) {
	// 400x800 at 50 cols of 8x16 cells: 400px wide, 800px tall = 50 rows.
	if got := StripRows(400, 800, 50, 8, 16); got != 50 {
		t.Fatalf("StripRows = %d, want 50", got)
	}
}

func TestStripPageRenderRows(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 200; x++ {
			img.Set(x, y, color.RGBA{uint8(y), 0, uint8(x), 255})
		}
	}
	for _, proto := range []Protocol{ProtocolSextants, ProtocolBlocks, ProtocolKitty, ProtocolSixel} {
		p, err := PrepareStripPage(img, proto, 30, 0, 0)
		if err != nil {
			t.Fatalf("%s: %v", proto, err)
		}
		if p.Rows <= 10 {
			t.Fatalf("%s: tall page got only %d rows", proto, p.Rows)
		}
		out, err := p.RenderRows(proto, 3, 11, 50, 70, 0, 0)
		if err != nil {
			t.Fatalf("%s: %v", proto, err)
		}
		if got := strings.Count(out, "\n") + 1; got != 8 {
			t.Errorf("%s: band has %d lines, want 8", proto, got)
		}
	}
}

func TestStripFiller(t *testing.T) {
	out := StripFiller(5, 20, "end")
	if strings.Count(out, "\n") != 4 || !strings.Contains(out, "end") {
		t.Fatalf("unexpected filler %q", out)
	}
}
