package termimg

import (
	"bytes"
	"image"
	"strconv"
)

// sextantBase is U+1FB00, the first "Block Sextant" in the Symbols for
// Legacy Computing block (Unicode 13). The block encodes every 2x3 cell
// pattern except the four that already exist elsewhere: empty, full, and
// the left/right half blocks.
const sextantBase = 0x1FB00

// Sextant masks that Unicode does not allocate in the sextant block
// because older characters already cover them.
const (
	sextantEmpty     = 0b000000
	sextantLeftHalf  = 0b010101 // ▌
	sextantRightHalf = 0b101010 // ▐
	sextantFull      = 0b111111
)

// sextantRune maps a 6-bit sub-pixel mask to its glyph. Bit order follows
// the Unicode sextant numbering: bit0=top-left, bit1=top-right,
// bit2=middle-left, bit3=middle-right, bit4=bottom-left, bit5=bottom-right;
// a set bit is foreground.
func sextantRune(mask int) rune {
	switch mask {
	case sextantEmpty:
		return ' '
	case sextantLeftHalf:
		return '▌'
	case sextantRightHalf:
		return '▐'
	case sextantFull:
		return '█'
	}
	// The block skips the two half-block masks, so code points after
	// each skipped value shift down by one.
	offset := mask - 1
	if mask > sextantLeftHalf {
		offset--
	}
	if mask > sextantRightHalf {
		offset--
	}
	return rune(sextantBase + offset)
}

// renderSextants draws img into cols x rows terminal cells, treating each
// cell as a 2x3 grid of sub-pixels. A typical 1:2 cell makes each sub-pixel
// close to square, so this gives 1.5x the vertical detail of quadrants
// without stretching. Only terminals that draw the sextant glyphs
// themselves (or ship a font with them) render this cleanly, which is why
// Detect opts in per terminal instead of making it the default fallback.
func renderSextants(img image.Image, cols, rows int) string {
	gw, gh := cols*2, rows*3
	grid := boxDownsample(img, gw, gh)

	var b bytes.Buffer
	b.Grow(rows * cols * 36)

	var px [6]avgColor
	for row := range rows {
		for col := range cols {
			for i := range 6 {
				x := col*2 + i%2
				y := row*3 + i/2
				px[i] = grid[y*gw+x]
			}
			mask, fg, bg := bestSplit6(px)
			writeCell(&b, sextantRune(mask), fg, bg)
		}
		b.WriteString("\x1b[0m")
		if row < rows-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// bestSplit6 divides six sub-pixels into a foreground and background group
// with the lowest within-group color variance. A mask and its complement
// describe the same split, so only masks with bit5 clear are tried and the
// bottom-right sub-pixel always lands in the background group.
func bestSplit6(px [6]avgColor) (mask int, fg, bg avgColor) {
	bestCost := -1.0
	for m := 0; m < 32; m++ {
		var sumFG, sumBG avgColor
		var nFG, nBG int
		for i, p := range px {
			if m&(1<<i) != 0 {
				sumFG.add(p)
				nFG++
			} else {
				sumBG.add(p)
				nBG++
			}
		}
		meanFG := sumFG.mean(nFG)
		meanBG := sumBG.mean(nBG)

		cost := 0.0
		for i, p := range px {
			if m&(1<<i) != 0 {
				cost += p.sqDist(meanFG)
			} else {
				cost += p.sqDist(meanBG)
			}
		}
		if bestCost < 0 || cost < bestCost {
			bestCost = cost
			mask, fg, bg = m, meanFG, meanBG
		}
	}
	return mask, fg, bg
}

// writeCell emits one truecolor cell: foreground and background SGR
// followed by the glyph.
func writeCell(b *bytes.Buffer, glyph rune, fg, bg avgColor) {
	fr, fgc, fb := fg.clamp()
	br, bgc, bb := bg.clamp()
	b.WriteString("\x1b[38;2;")
	b.WriteString(strconv.Itoa(int(fr)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(fgc)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(fb)))
	b.WriteString("m\x1b[48;2;")
	b.WriteString(strconv.Itoa(int(br)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(bgc)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(bb)))
	b.WriteByte('m')
	b.WriteRune(glyph)
}
