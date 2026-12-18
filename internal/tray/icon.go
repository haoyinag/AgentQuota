package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/haoyinag/agent-quota/internal/model"
)

var (
	iconGreen  = buildCircleICO(color.RGBA{34, 197, 94, 255}, color.RGBA{21, 128, 61, 255})
	iconYellow = buildCircleICO(color.RGBA{245, 158, 11, 255}, color.RGBA{180, 83, 9, 255})
	iconRed    = buildCircleICO(color.RGBA{239, 68, 68, 255}, color.RGBA{185, 28, 28, 255})
	iconGray   = buildCircleICO(color.RGBA{156, 163, 175, 255}, color.RGBA{107, 114, 128, 255})
)

// IconForStatus returns a pre-rendered Windows ICO byte slice for the given status.
func IconForStatus(st model.Status) []byte {
	switch st {
	case model.StatusOK:
		return iconGreen
	case model.StatusWarn:
		return iconYellow
	case model.StatusCrit:
		return iconRed
	default:
		return iconGray
	}
}

// buildCircleICO generates a 32x32 antialiased circular status icon wrapped in ICO format.
func buildCircleICO(fill, border color.RGBA) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)/2.0, float64(size-1)/2.0
	outerR := 13.0
	innerR := 10.5

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist <= innerR {
				img.SetNRGBA(x, y, color.NRGBA{fill.R, fill.G, fill.B, 255})
			} else if dist <= outerR {
				// Smooth blend between fill and border
				t := (dist - innerR) / (outerR - innerR)
				c := lerpColor(fill, border, t)
				img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
			} else if dist < outerR+1.2 {
				alpha := uint8(math.Round((1.0 - (dist-outerR)/1.2) * 255))
				img.SetNRGBA(x, y, color.NRGBA{border.R, border.G, border.B, alpha})
			}
		}
	}

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	pngBytes := pngBuf.Bytes()

	// Wrap PNG inside a standard Windows ICO container (supported since Windows Vista).
	var ico bytes.Buffer
	// ICONDIR (6 bytes)
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // type: ICO
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // count: 1
	// ICONDIRENTRY (16 bytes)
	ico.WriteByte(size)                                             // width
	ico.WriteByte(size)                                             // height
	ico.WriteByte(0)                                                // color count
	ico.WriteByte(0)                                                // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))          // planes
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))         // bit count
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(pngBytes)))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(22))         // offset = 6 + 16
	ico.Write(pngBytes)

	return ico.Bytes()
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: 255,
	}
}
