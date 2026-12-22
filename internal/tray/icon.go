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

// IconForStatus returns a pre-rendered classic circular Windows ICO byte slice for the given status.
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

type liquidPalette struct {
	frontTop color.RGBA
	frontBot color.RGBA
	crest    color.RGBA
	back     color.RGBA
}

func paletteForStatus(st model.Status) liquidPalette {
	switch st {
	case model.StatusOK:
		// Vivid aqua/cyan water so it reads unmistakably as liquid water rather than a green battery.
		return liquidPalette{
			frontTop: color.RGBA{6, 182, 212, 255},   // cyan-500
			frontBot: color.RGBA{2, 132, 199, 255},   // sky-600
			crest:    color.RGBA{165, 243, 252, 255}, // cyan-200 bright wave foam
			back:     color.RGBA{14, 116, 144, 210},  // cyan-700 deeper rear wave
		}
	case model.StatusWarn:
		return liquidPalette{
			frontTop: color.RGBA{245, 158, 11, 255},  // amber-500
			frontBot: color.RGBA{217, 119, 6, 255},   // amber-600
			crest:    color.RGBA{254, 240, 138, 255}, // yellow-200
			back:     color.RGBA{180, 83, 9, 210},
		}
	case model.StatusCrit:
		return liquidPalette{
			frontTop: color.RGBA{244, 63, 94, 255},   // rose-500
			frontBot: color.RGBA{220, 38, 38, 255},   // red-600
			crest:    color.RGBA{254, 202, 202, 255}, // red-200
			back:     color.RGBA{159, 18, 57, 215},
		}
	default:
		return liquidPalette{
			frontTop: color.RGBA{148, 163, 184, 235},
			frontBot: color.RGBA{100, 116, 139, 235},
			crest:    color.RGBA{226, 232, 240, 245},
			back:     color.RGBA{71, 85, 105, 195},
		}
	}
}

// RenderWaterTankRGBA renders a full-bleed crystal round water-tank (fishbowl) icon at exact DPI pixel size.
// It uses 2x2 supersampled SDF for crisp edges, wide dual-layer sloshing sine waves, a bright meniscus crest,
// and subtle glass reflection — with no opaque center text blocking the water surface.
func RenderWaterTankRGBA(size int, percent float64, st model.Status, phase float64, badge rune) *image.NRGBA {
	if size < 16 {
		size = 16
	}
	if size > 1024 {
		size = 1024
	}
	percent = clampPercent(percent)

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	pal := paletteForStatus(st)

	// Full-bleed round water bowl centered in a 24x24 viewBox (radius 10.2 -> uses 88% of canvas width).
	const (
		cx        = 12.0
		cy        = 12.0
		outerR    = 10.35
		wallThick = 1.35
		innerR    = outerR - wallThick // 9.0
		haloOuter = outerR + 1.15      // 11.5
		yInnerTop = cy - innerR + 0.4  // 3.4
		yInnerBot = cy + innerR - 0.2  // 20.8
	)

	// Always keep a visible low-tide rippling wave (~18%) even at 0% so the water tank stays unmistakably alive.
	fillRatio := 0.42
	if st != model.StatusUnknown {
		fillRatio = 0.18 + 0.76*(percent/100.0)
	}
	baseY := yInnerBot - fillRatio*(yInnerBot-yInnerTop)

	// Generous wave amplitude (2.2 viewBox units = ~2-3px peak-to-trough) so sloshing motion is clearly visible at 16-32px.
	amp := 2.15
	if fillRatio > 0.88 {
		amp = 1.45
	} else if fillRatio < 0.24 {
		amp = 1.55
	}

	subOffsets := [4][2]float64{
		{0.25, 0.25},
		{0.75, 0.25},
		{0.25, 0.75},
		{0.75, 0.75},
	}

	scale := 24.0 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var accR, accG, accB, accA float64
			for _, off := range subOffsets {
				vx := (float64(px) + off[0]) * scale
				vy := (float64(py) + off[1]) * scale
				c := sampleWaterGlobe(vx, vy, cx, cy, outerR, innerR, haloOuter, yInnerBot, baseY, amp, phase, pal)
				a := float64(c.A) / 255.0
				accR += float64(c.R) * a
				accG += float64(c.G) * a
				accB += float64(c.B) * a
				accA += a
			}
			avgA := accA / 4.0
			if avgA > 0.004 {
				img.SetNRGBA(px, py, color.NRGBA{
					R: clampByte(accR / accA),
					G: clampByte(accG / accA),
					B: clampByte(accB / accA),
					A: clampByte(avgA * 255.0),
				})
			}
		}
	}

	return img
}

func sampleWaterGlobe(
	vx, vy, cx, cy, outerR, innerR, haloOuter, yInnerBot, baseY, amp, phase float64,
	pal liquidPalette,
) color.NRGBA {
	dx := vx - cx
	dy := vy - cy
	dist := math.Sqrt(dx*dx + dy*dy)

	// 1. Soft dark outer halo so the glass sphere stands out crisply on both light and dark taskbars.
	if dist > outerR {
		if dist < haloOuter {
			t := 1.0 - (dist-outerR)/(haloOuter-outerR)
			return color.NRGBA{15, 23, 42, clampByte(t * 170.0)}
		}
		return color.NRGBA{}
	}

	// 2. Glass sphere rim (bright icy-white top highlight tapering to soft glass blue-gray at bottom).
	if dist >= innerR {
		topT := clampFloat((-dy/outerR+1.0)*0.5, 0, 1)
		rim := lerpColor(color.RGBA{148, 163, 184, 255}, color.RGBA{248, 250, 252, 255}, topT)
		return color.NRGBA{rim.R, rim.G, rim.B, 255}
	}

	// 3. Inside glass cavity: subtle dark-tinted translucent glass backdrop so empty space contrasts with water.
	res := color.NRGBA{15, 23, 42, 132}

	// Dual-layer rolling sine waves spanning the wide circular bowl.
	waveFront := baseY + amp*math.Sin(vx*0.42-phase)
	waveBack := baseY - 0.35 + amp*0.85*math.Sin(vx*0.38+phase*0.85+2.0)

	if vy >= waveFront {
		depthT := 0.0
		if yInnerBot > waveFront {
			depthT = clampFloat((vy-waveFront)/(yInnerBot-waveFront), 0, 1)
		}
		liq := lerpColor(pal.frontTop, pal.frontBot, depthT)
		// Bright foam/meniscus crest along the wave curve makes the wave motion pop immediately.
		if vy-waveFront < 1.75 {
			crestT := 1.0 - (vy-waveFront)/1.75
			liq = lerpColor(liq, pal.crest, crestT*0.85)
		}
		res = color.NRGBA{liq.R, liq.G, liq.B, liq.A}
	} else if vy >= waveBack {
		res = blendOver(res, color.NRGBA{pal.back.R, pal.back.G, pal.back.B, pal.back.A})
	}

	// 4. Curved glass specular highlight arc in upper-left quadrant (classic crystal water bowl cue).
	if dx < -0.5 && dy < -0.5 {
		arcDist := math.Abs(dist - (innerR - 1.55))
		if arcDist < 0.85 {
			angle := math.Atan2(dy, dx) // top-left is around -2.35 rad (-135 deg)
			angDiff := math.Abs(angle - (-2.35))
			if angDiff < 0.65 {
				strength := (1.0 - arcDist/0.85) * (1.0 - angDiff/0.65)
				res = blendOver(res, color.NRGBA{255, 255, 255, clampByte(strength * 155.0)})
			}
		}
	}

	return res
}

// EncodeICO wraps an NRGBA image inside a standard Windows ICO container (PNG payload).
func EncodeICO(img *image.NRGBA) []byte {
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	pngBytes := pngBuf.Bytes()

	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	var ico bytes.Buffer
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	ico.WriteByte(byte(w))
	ico.WriteByte(byte(h))
	ico.WriteByte(0)
	ico.WriteByte(0)
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(pngBytes)))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(22))
	ico.Write(pngBytes)
	return ico.Bytes()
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
				t := (dist - innerR) / (outerR - innerR)
				c := lerpColor(fill, border, t)
				img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
			} else if dist < outerR+1.2 {
				alpha := uint8(math.Round((1.0 - (dist-outerR)/1.2) * 255))
				img.SetNRGBA(x, y, color.NRGBA{border.R, border.G, border.B, alpha})
			}
		}
	}

	return EncodeICO(img)
}

func blendOver(dst, src color.NRGBA) color.NRGBA {
	sa := float64(src.A) / 255.0
	da := float64(dst.A) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 0.0001 {
		return color.NRGBA{}
	}
	r := (float64(src.R)*sa + float64(dst.R)*da*(1.0-sa)) / outA
	g := (float64(src.G)*sa + float64(dst.G)*da*(1.0-sa)) / outA
	b := (float64(src.B)*sa + float64(dst.B)*da*(1.0-sa)) / outA
	return color.NRGBA{
		R: clampByte(r),
		G: clampByte(g),
		B: clampByte(b),
		A: clampByte(outA * 255.0),
	}
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	t = clampFloat(t, 0, 1)
	return color.RGBA{
		R: uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: 255,
	}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
