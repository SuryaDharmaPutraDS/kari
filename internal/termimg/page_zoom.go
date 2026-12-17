package termimg

import (
	"image"
	"image/draw"
	"strings"
)

// PageView reports how a zoomed page sits in its box: whether part of it
// is cut off, so the caller knows when panning means anything.
type PageView struct {
	Cropped bool    // the zoomed page is taller than the box
	Visible float64 // share of the page height on screen (1 = all)
}

// RenderPageZoom renders img like RenderPage at zoomPct percent of its
// fitted size. Below 100 the page shrinks and is centered in the box.
// Above 100 it grows; the part that does not fit is cut off and panY
// (0 = top, 1 = bottom) picks which band of the page shows. The page
// stays horizontally centered.
func RenderPageZoom(img image.Image, protocol Protocol, boxW, boxH, zoomPct int, panY float64,
	imageID uint32, termCols, termRows int) (string, PageView, error) {
	if zoomPct <= 0 || zoomPct == 100 || boxW <= 0 || boxH <= 0 {
		s, err := RenderPage(img, protocol, boxW, boxH, imageID, termCols, termRows)
		return s, PageView{}, err
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		s, err := RenderPage(img, protocol, boxW, boxH, imageID, termCols, termRows)
		return s, PageView{}, err
	}
	z := float64(zoomPct) / 100
	cols, rows := fitBox(b.Dx(), b.Dy(), boxW, boxH)
	if z < 1 {
		innerH := max(1, int(float64(rows)*z+0.5))
		page, err := RenderPage(img, protocol, boxW, innerH, imageID, termCols, termRows)
		if err != nil {
			return "", PageView{}, err
		}
		top := (boxH - innerH) / 2
		return padPage(page, top, boxH-innerH-top, boxW), PageView{}, nil
	}
	// Zoomed in: the page would be cols*z x rows*z cells. Keep the band
	// of the source that fits the box.
	vw, vh := float64(cols)*z, float64(rows)*z
	fracW := min(1, float64(boxW)/vw)
	fracH := min(1, float64(boxH)/vh)
	cw := max(1, int(float64(b.Dx())*fracW))
	ch := max(1, int(float64(b.Dy())*fracH))
	panY = min(1, max(0, panY))
	x0 := b.Min.X + (b.Dx()-cw)/2
	y0 := b.Min.Y + int(panY*float64(b.Dy()-ch))
	crop := cropImage(img, image.Rect(x0, y0, x0+cw, y0+ch))
	s, err := RenderPage(crop, protocol, boxW, boxH, imageID, termCols, termRows)
	return s, PageView{Cropped: fracH < 1, Visible: fracH}, err
}

// cropImage copies the rect part of img into a new image at origin 0,0,
// so the scalers downstream never see an offset bounds.
func cropImage(img image.Image, r image.Rectangle) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

// padPage adds black rows above and below a rendered page.
func padPage(page string, top, bottom, boxW int) string {
	blank := readerBGOn + strings.Repeat(" ", boxW) + readerReset
	var out strings.Builder
	for range top {
		out.WriteString(blank)
		out.WriteByte('\n')
	}
	out.WriteString(page)
	for range bottom {
		out.WriteByte('\n')
		out.WriteString(blank)
	}
	return out.String()
}
