package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"strings"
)

const icon16x16 = `
..##....###.....
...##.....###...
######.....#####
######.....#####
...##.....###...
..##....###.....
...##.....###...
######.....#####
######.....#####
...##.....###...
..##....###.....
...##.....###...
######.....#####
######.....#####
...##.....###...
..##....###.....
`

const (
	back = "."
	front = "#"
)

var fg = color.RGBA{R: 210, G: 210, B: 210, A: 255}

func makeIcon() []byte {
	if runtime.GOOS == "windows" {
		return encodeICO(generateImage16())
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, generateImage32())
	return buf.Bytes()
}

// generateImage16 draws the icon at 16×16, the native system-tray size on Windows.
func generateImage16() *image.RGBA {
	const (
		size = 16
		a    = 1 // ellipse horizontal semi-axis
		b    = 2 // ellipse vertical semi-axis
		xL   = 7 // left ellipse center x (tube opening)
		xR   = 13 // right half-ellipse center x (tube far end)
	)

	img := image.NewRGBA(image.Rect(0, 0, size, size))

	set := func(x, y int) {
		if x >= 0 && x < size && y >= 0 && y < size {
			img.Set(x, y, fg)
		}
	}

	rows := strings.Split(icon16x16, "\n")
	irow := 0
	for _, row := range rows {
		if row == "" {
			continue
		}
		for i, chr := range row {
			switch chr {
			case rune(front[0]):
				set(i, irow)
			}
		}
		irow++
		if irow == size {
			break
		}
	}

	return img
}

// generateImage32 draws the icon at 32×32 for non-Windows platforms.
func generateImage32() *image.RGBA {
	const (
		size = 32
		a    = 2
		b    = 4
		xL   = 16
		xR   = 28
	)

	img := image.NewRGBA(image.Rect(0, 0, size, size))

	set := func(x, y int) {
		if x >= 0 && x < size && y >= 0 && y < size {
			img.Set(x, y, fg)
		}
	}

	tubeCenters := []int{5, 13, 21}

	for _, yc := range tubeCenters {
		for x := xL; x <= xR; x++ {
			set(x, yc-b)
			set(x, yc+b)
		}
		for deg := 0.0; deg < 360.0; deg += 0.5 {
			rad := deg * math.Pi / 180
			x := xL + int(math.Round(float64(a)*math.Cos(rad)))
			y := yc + int(math.Round(float64(b)*math.Sin(rad)))
			set(x, y)
		}
		for deg := -90.0; deg <= 90.0; deg += 0.5 {
			rad := deg * math.Pi / 180
			x := xR + int(math.Round(float64(a)*math.Cos(rad)))
			y := yc + int(math.Round(float64(b)*math.Sin(rad)))
			set(x, y)
		}
	}

	for _, ay := range tubeCenters {
		for x := 1; x <= 11; x++ {
			set(x, ay-1)
			set(x, ay)
			set(x, ay+1)
		}
		for x := 9; x <= 13; x++ {
			spread := 13 - x
			for dy := -spread; dy <= spread; dy++ {
				set(x, ay+dy)
			}
		}
	}

	return img
}

// encodeICO wraps image data in a 24 bpp BMP-based ICO with a 1-bit AND mask.
// 24 bpp has no alpha channel; transparency is controlled entirely by the AND
// mask, which works in both composited and non-composited rendering modes.
func encodeICO(img *image.RGBA) []byte {
	size := img.Bounds().Dx()

	var bmp bytes.Buffer
	wu16 := func(v uint16) { binary.Write(&bmp, binary.LittleEndian, v) }
	wi32 := func(v int32)  { binary.Write(&bmp, binary.LittleEndian, v) }
	wu32 := func(v uint32) { binary.Write(&bmp, binary.LittleEndian, v) }

	// BITMAPINFOHEADER (40 bytes), 24 bpp.
	wu32(40)
	wi32(int32(size))
	wi32(int32(size * 2)) // biHeight doubled: XOR rows + AND mask rows
	wu16(1)               // biPlanes
	wu16(24)              // biBitCount
	wu32(0)               // biCompression: BI_RGB
	wu32(0)               // biSizeImage
	wi32(0)               // biXPelsPerMeter
	wi32(0)               // biYPelsPerMeter
	wu32(0)               // biClrUsed
	wu32(0)               // biClrImportant

	// XOR mask: 24 bpp BGR pixels, bottom-up, DWORD-aligned rows.
	xorRowBytes := (size*3 + 3) &^ 3
	for y := size - 1; y >= 0; y-- {
		row := make([]byte, xorRowBytes)
		for x := 0; x < size; x++ {
			c := img.RGBAAt(x, y)
			row[x*3+0] = c.B
			row[x*3+1] = c.G
			row[x*3+2] = c.R
		}
		bmp.Write(row)
	}

	// AND mask: 1 bpp, DWORD-aligned rows, bottom-up.
	// Bit 1 → transparent; bit 0 → opaque (use XOR pixel).
	andRowBytes := (size + 31) / 32 * 4
	for y := size - 1; y >= 0; y-- {
		row := make([]byte, andRowBytes)
		for x := 0; x < size; x++ {
			if img.RGBAAt(x, y).A == 0 {
				row[x/8] |= 1 << uint(7-x%8)
			}
		}
		bmp.Write(row)
	}

	// ICO container.
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, uint16(0)) // reserved
	binary.Write(&ico, binary.LittleEndian, uint16(1)) // type: ICO
	binary.Write(&ico, binary.LittleEndian, uint16(1)) // image count

	ico.WriteByte(byte(size))
	ico.WriteByte(byte(size))
	ico.WriteByte(0) // color count
	ico.WriteByte(0) // reserved
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(24))
	binary.Write(&ico, binary.LittleEndian, uint32(bmp.Len()))
	binary.Write(&ico, binary.LittleEndian, uint32(6+16))

	ico.Write(bmp.Bytes())
	return ico.Bytes()
}
