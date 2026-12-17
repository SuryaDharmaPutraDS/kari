package termimg

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
)

// StripPage is one manga page prepared for the continuous vertical
// (webtoon) reader: scaled to a fixed column width with its natural
// height in rows, so the reader can show any run of rows from it and
// pages stack top to bottom without gaps.
//
// Block protocols keep the whole page as ready text rows, so scrolling
// is pure slicing. Pixel protocols keep a pre-scaled, contrast-fixed
// image and crop the visible rows per frame. A StripPage is immutable
// once built and safe to share with render goroutines.
type StripPage struct {
	Cols, Rows int
	img        image.Image
	lines      []string
}

// IsBlockProtocol reports whether p draws with text cells (no pixel
// placements), which the vertical reader composes synchronously.
func IsBlockProtocol(p Protocol) bool {
	return p == ProtocolBlocks || p == ProtocolSextants
}

// CellSize returns the terminal cell size in pixels, falling back to the
// assumed 8x16 when the terminal does not report it.
func CellSize(termCols, termRows int) (w, h int) {
	return cellPixels(termCols, termRows)
}

// StripRows is the row count a srcW x srcH image takes when drawn cols
// cells wide on a cellW x cellH pixel grid, keeping its aspect ratio.
func StripRows(srcW, srcH, cols, cellW, cellH int) int {
	if srcW <= 0 || srcH <= 0 || cols <= 0 || cellW <= 0 || cellH <= 0 {
		return 1
	}
	rows := (float64(cols*cellW) * float64(srcH) / float64(srcW)) / float64(cellH)
	return max(1, int(rows+0.5))
}

// PrepareStripPage builds the strip form of img for protocol at cols
// cells wide. termCols/termRows measure the real cell size, as in Render.
func PrepareStripPage(img image.Image, protocol Protocol, cols, termCols, termRows int) (*StripPage, error) {
	if cols <= 0 {
		return nil, fmt.Errorf("termimg: invalid strip width %d", cols)
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return nil, fmt.Errorf("termimg: empty image")
	}
	img = autocontrastPage(img)
	cw, ch := cellPixels(termCols, termRows)
	rows := StripRows(b.Dx(), b.Dy(), cols, cw, ch)
	page := &StripPage{Cols: cols, Rows: rows}

	switch {
	case IsBlockProtocol(protocol):
		var raw string
		if protocol == ProtocolSextants {
			raw = renderSextants(img, cols, rows)
		} else {
			raw = renderQuadrants(img, cols, rows)
		}
		page.lines = strings.Split(raw, "\n")
	case protocol == ProtocolNone:
		return nil, fmt.Errorf("termimg: no image protocol")
	default:
		// Shrink once to display pixels so every per-frame crop encodes
		// only what the terminal will show.
		pxW := min(b.Dx(), cols*cw)
		pxH := max(1, int(float64(b.Dy())*float64(pxW)/float64(b.Dx())+0.5))
		if pxW < b.Dx() {
			page.img = resizeBox(img, pxW, pxH)
		} else {
			page.img = toRGBA(img)
		}
	}
	return page, nil
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// RenderRows draws rows [r0, r1) of the page horizontally centered in a
// boxW-wide reader band, on the reader's black background. It returns
// exactly r1-r0 lines. imageID is the Kitty slot for this band; other
// protocols ignore it.
func (p *StripPage) RenderRows(protocol Protocol, r0, r1, boxW int, imageID uint32, termCols, termRows int) (string, error) {
	r0 = max(0, r0)
	r1 = min(p.Rows, r1)
	if r1 <= r0 {
		return "", fmt.Errorf("termimg: empty strip band %d..%d", r0, r1)
	}
	n := r1 - r0
	cols := min(p.Cols, boxW)
	xOff := max(0, (boxW-cols)/2)

	if p.lines != nil {
		pad := strings.Repeat(" ", xOff)
		fill := max(0, boxW-xOff-cols)
		out := make([]string, 0, n)
		for _, ln := range p.lines[r0:r1] {
			out = append(out, bgLine(pad, ln, fill))
		}
		return strings.Join(out, "\n"), nil
	}

	ib := p.img.Bounds()
	y0 := ib.Min.Y + int(float64(r0)*float64(ib.Dy())/float64(p.Rows)+0.5)
	y1 := ib.Min.Y + int(float64(r1)*float64(ib.Dy())/float64(p.Rows)+0.5)
	y1 = min(max(y1, y0+1), ib.Max.Y)
	crop := p.img.(*image.RGBA).SubImage(image.Rect(ib.Min.X, y0, ib.Max.X, y1))

	switch protocol {
	case ProtocolKitty:
		return renderKittyPage(crop, cols, n, boxW, xOff, imageID, termCols, termRows)
	case ProtocolIterm:
		return renderItermPage(crop, cols, n, boxW, xOff)
	case ProtocolSixel:
		return renderSixelPage(crop, cols, n, boxW, xOff, termCols, termRows)
	}
	return "", fmt.Errorf("termimg: protocol %s cannot draw strip pages", protocol)
}

// StripFiller returns n black reader rows boxW wide, with label centered
// on the middle row (empty label for plain black).
func StripFiller(n, boxW int, label string) string {
	if n <= 0 {
		return ""
	}
	rows := make([]string, n)
	blank := readerBGOn + strings.Repeat(" ", boxW) + readerReset
	for i := range rows {
		rows[i] = blank
	}
	if label != "" {
		r := []rune(label)
		if len(r) > boxW {
			r = r[:boxW]
		}
		left := (boxW - len(r)) / 2
		rows[n/2] = readerBGOn + "\x1b[38;2;141;141;141m" + strings.Repeat(" ", left) + string(r) +
			strings.Repeat(" ", boxW-left-len(r)) + readerReset
	}
	return strings.Join(rows, "\n")
}
