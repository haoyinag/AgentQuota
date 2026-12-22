package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestRenderWaterTankRGBA_SizesAndAnimation(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32} {
		imgA := RenderWaterTankRGBA(size, 75, model.StatusOK, 0.0, 'A')
		imgB := RenderWaterTankRGBA(size, 75, model.StatusOK, 1.8, 'A')

		if imgA.Bounds().Dx() != size || imgA.Bounds().Dy() != size {
			t.Fatalf("size %d: got bounds %v", size, imgA.Bounds())
		}
		// Corners should stay transparent outside the tapered glass.
		if imgA.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("size %d: expected transparent top-left corner, got alpha=%d", size, imgA.NRGBAAt(0, 0).A)
		}
		// Wave phase change must visibly alter pixels inside the glass.
		if bytes.Equal(imgA.Pix, imgB.Pix) {
			t.Fatalf("size %d: expected different frames for phase 0 vs 1.8", size)
		}
	}
}

func TestRenderWaterTankRGBA_WaterLevelChangesPixels(t *testing.T) {
	low := RenderWaterTankRGBA(24, 15, model.StatusCrit, 0.5, 'C')
	high := RenderWaterTankRGBA(24, 90, model.StatusOK, 0.5, 'C')

	if bytes.Equal(low.Pix, high.Pix) {
		t.Fatal("expected different pixels for 15% crit vs 90% ok")
	}

	// Verify ICO encoding produces a valid header.
	ico := EncodeICO(high)
	if len(ico) <= 22 || ico[2] != 1 {
		t.Fatalf("expected valid ICO payload, got len=%d", len(ico))
	}

	if out := os.Getenv("AGENT_QUOTA_PREVIEW_OUT"); out != "" {
		writePreviewSheet(t, out)
	}
}

func writePreviewSheet(t *testing.T, outPath string) {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, 640, 260))
	fill := func(y0, h int, c color.NRGBA) {
		for y := y0; y < y0+h; y++ {
			for x := 0; x < 640; x++ {
				canvas.SetNRGBA(x, y, c)
			}
		}
	}
	fill(0, 130, color.NRGBA{24, 24, 27, 255})
	fill(130, 130, color.NRGBA{241, 245, 249, 255})

	blit := func(src *image.NRGBA, ox, oy, scale int) {
		b := src.Bounds()
		for sy := 0; sy < b.Dy(); sy++ {
			for sx := 0; sx < b.Dx(); sx++ {
				sc := src.NRGBAAt(sx, sy)
				if sc.A == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						tx, ty := ox+sx*scale+dx, oy+sy*scale+dy
						canvas.SetNRGBA(tx, ty, blendOver(canvas.NRGBAAt(tx, ty), sc))
					}
				}
			}
		}
	}

	samples := []struct {
		pct   float64
		st    model.Status
		phase float64
	}{
		{75, model.StatusOK, 0.0},
		{75, model.StatusOK, 1.8},
		{38, model.StatusWarn, 0.9},
		{0, model.StatusCrit, 2.2},
	}
	for _, bgY := range []int{0, 130} {
		for i, s := range samples {
			bx := 20 + i*155
			img32 := RenderWaterTankRGBA(32, s.pct, s.st, s.phase, 0)
			img24 := RenderWaterTankRGBA(24, s.pct, s.st, s.phase, 0)
			img16 := RenderWaterTankRGBA(16, s.pct, s.st, s.phase, 0)
			blit(img32, bx, bgY+12, 3)
			blit(img16, bx+104, bgY+18, 1)
			blit(img24, bx+104, bgY+48, 1)
			blit(img32, bx+104, bgY+82, 1)
		}
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, canvas); err != nil {
		t.Fatal(err)
	}
}
