package termimg

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func zoomTestImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 40, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 40; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if y < 60 {
				c = color.RGBA{0, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestRenderPageZoomKeepsBoxHeight(t *testing.T) {
	for _, z := range []int{40, 70, 100, 150, 300} {
		s, _, err := RenderPageZoom(zoomTestImage(), ProtocolSextants, 60, 20, z, 0, 0, 80, 24)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(s, "\n") + 1; n != 20 {
			t.Fatalf("zoom %d: %d lines, want 20", z, n)
		}
	}
}

func TestRenderPageZoomPans(t *testing.T) {
	_, view, _ := RenderPageZoom(zoomTestImage(), ProtocolSextants, 60, 20, 100, 0, 0, 80, 24)
	if view.Cropped {
		t.Fatal("100% must not crop")
	}
	top, view, _ := RenderPageZoom(zoomTestImage(), ProtocolSextants, 60, 20, 200, 0, 0, 80, 24)
	bottom, _, _ := RenderPageZoom(zoomTestImage(), ProtocolSextants, 60, 20, 200, 1, 0, 80, 24)
	if !view.Cropped || top == bottom {
		t.Fatalf("200%% should crop and pan (cropped=%v same=%v)", view.Cropped, top == bottom)
	}
}
