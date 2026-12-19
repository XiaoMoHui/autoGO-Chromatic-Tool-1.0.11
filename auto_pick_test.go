package main

import (
	"image"
	"image/color"
	"testing"
)

func fillNRGBARect(img *image.NRGBA, rect image.Rectangle, c color.NRGBA) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func assertPickPointsUniqueInRect(t *testing.T, points []image.Point, rect image.Rectangle) {
	t.Helper()

	seen := make(map[image.Point]struct{}, len(points))
	for _, point := range points {
		if !point.In(rect) {
			t.Fatalf("point out of rect: %v not in %v (%v)", point, rect, points)
		}
		if _, exists := seen[point]; exists {
			t.Fatalf("duplicate point: %v in %v", point, points)
		}
		seen[point] = struct{}{}
	}
}

func maxPickNeighborColorDiff(img image.Image, p image.Point) float64 {
	bounds := img.Bounds()
	cr, cg, cb, _ := img.At(p.X, p.Y).RGBA()
	center := [3]uint8{uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8)}
	maxDiff := 0.0
	for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := p.X+delta[0], p.Y+delta[1]
		if nx < bounds.Min.X || nx >= bounds.Max.X || ny < bounds.Min.Y || ny >= bounds.Max.Y {
			continue
		}
		r, g, b, _ := img.At(nx, ny).RGBA()
		diff := rgbPickDistance(center[0], center[1], center[2], uint8(r>>8), uint8(g>>8), uint8(b>>8))
		if diff > maxDiff {
			maxDiff = diff
		}
	}
	return maxDiff
}

func TestAutoPickSmartPrefersFeaturePointsAndSpreads(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 60, 40))
	background := color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff}
	fillNRGBARect(img, image.Rect(0, 0, 60, 40), background)
	fillNRGBARect(img, image.Rect(5, 5, 15, 15), color.NRGBA{R: 0xf0, G: 0x10, B: 0x10, A: 0xff})
	fillNRGBARect(img, image.Rect(40, 20, 55, 35), color.NRGBA{R: 0x10, G: 0x30, B: 0xf0, A: 0xff})
	fillNRGBARect(img, image.Rect(25, 4, 31, 11), color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})

	rect := image.Rect(0, 0, 60, 40)
	points := autoPickPoints(autoPickRequest{
		Image:       img,
		Rect:        rect,
		Count:       8,
		Mode:        autoPickModeSmart,
		MinDistance: 3,
	})

	if len(points) != 8 {
		t.Fatalf("point count mismatch: want 8 got %d (%v)", len(points), points)
	}
	assertPickPointsUniqueInRect(t, points, rect)

	featurePoints := 0
	for _, point := range points {
		if maxPickNeighborColorDiff(img, point) >= 30 {
			featurePoints++
		}
	}
	if featurePoints < 4 {
		t.Fatalf("smart pick should prefer edge/feature points, got only %d (%v)", featurePoints, points)
	}

	classes := distinctPointColorBuckets(t, img, points)
	if len(classes) < 2 {
		t.Fatalf("smart pick should cover multiple color classes, got %d (%v)", len(classes), points)
	}
}

func TestAutoPickSmartFirstPointIsRectCenter(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 61, 41))
	fillNRGBARect(img, image.Rect(0, 0, 61, 41), color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff})
	fillNRGBARect(img, image.Rect(2, 2, 9, 9), color.NRGBA{R: 0xf0, G: 0x10, B: 0x10, A: 0xff})

	cases := []struct {
		name   string
		rect   image.Rectangle
		want   image.Point
		counts []int
	}{
		{name: "odd size", rect: image.Rect(0, 0, 61, 41), want: image.Pt(30, 20), counts: []int{1, 6}},
		{name: "even size", rect: image.Rect(10, 5, 20, 15), want: image.Pt(15, 10), counts: []int{1, 6}},
		{name: "single pixel", rect: image.Rect(7, 8, 8, 9), want: image.Pt(7, 8), counts: []int{1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, count := range tc.counts {
				points := autoPickPoints(autoPickRequest{
					Image:       img,
					Rect:        tc.rect,
					Count:       count,
					Mode:        autoPickModeSmart,
					MinDistance: 2,
				})
				if len(points) != count {
					t.Fatalf("count=%d: want %d points got %d (%v)", count, count, len(points), points)
				}
				if points[0] != tc.want {
					t.Fatalf("count=%d: first point should be rect center %v, got %v (%v)", count, tc.want, points[0], points)
				}
				assertPickPointsUniqueInRect(t, points, tc.rect)
			}
		})
	}
}

func TestAutoPickSmartFallsBackOnFlatImage(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	fillNRGBARect(img, image.Rect(0, 0, 20, 20), color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff})
	rect := image.Rect(0, 0, 20, 20)

	points := autoPickPoints(autoPickRequest{
		Image:       img,
		Rect:        rect,
		Count:       6,
		Mode:        autoPickModeSmart,
		MinDistance: 2,
	})

	if len(points) != 6 {
		t.Fatalf("point count mismatch: want 6 got %d (%v)", len(points), points)
	}
	assertPickPointsUniqueInRect(t, points, rect)
}

func TestAutoPickSeedOptimizeKeepsSeedAndStaysNear(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	fillNRGBARect(img, image.Rect(0, 0, 80, 40), color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff})
	fillNRGBARect(img, image.Rect(10, 14, 21, 25), color.NRGBA{R: 0xf0, G: 0x10, B: 0x10, A: 0xff})
	fillNRGBARect(img, image.Rect(62, 14, 73, 25), color.NRGBA{R: 0x10, G: 0x30, B: 0xf0, A: 0xff})

	rect := image.Rect(0, 0, 80, 40)
	seed := image.Pt(15, 20)
	points := autoPickPoints(autoPickRequest{
		Image:       img,
		Rect:        rect,
		Count:       8,
		Mode:        autoPickModeSeedOptimize,
		MinDistance: 2,
		Seed:        seed,
		HasSeed:     true,
	})

	if len(points) != 8 {
		t.Fatalf("point count mismatch: want 8 got %d (%v)", len(points), points)
	}
	if points[0] != seed {
		t.Fatalf("seed must be first point: want %v got %v", seed, points[0])
	}
	assertPickPointsUniqueInRect(t, points, rect)

	for _, point := range points {
		dx := point.X - seed.X
		dy := point.Y - seed.Y
		if dx*dx+dy*dy > 25*25 {
			t.Fatalf("optimized point %v is too far from seed %v (%v)", point, seed, points)
		}
	}
}

func TestAutoPickSeedOptimizeRequiresSeed(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	rect := image.Rect(0, 0, 20, 20)

	if points := autoPickPoints(autoPickRequest{
		Image: img,
		Rect:  rect,
		Count: 4,
		Mode:  autoPickModeSeedOptimize,
	}); len(points) != 0 {
		t.Fatalf("expected no points without seed, got %v", points)
	}

	seed := image.Pt(5, 5)
	points := autoPickPoints(autoPickRequest{
		Image:   img,
		Rect:    rect,
		Count:   1,
		Mode:    autoPickModeSeedOptimize,
		Seed:    seed,
		HasSeed: true,
	})
	if len(points) != 1 || points[0] != seed {
		t.Fatalf("expected only the seed point, got %v", points)
	}
}

func TestParseRangePickRectUsesInclusiveBounds(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 8))

	if _, ok := parseRangePickRect(img, defaultRangeText); ok {
		t.Fatal("default range text should be treated as unset")
	}
	if _, ok := parseRangePickRect(img, ""); ok {
		t.Fatal("empty range text should be invalid")
	}

	got, ok := parseRangePickRect(img, "2,3,4,5")
	if !ok {
		t.Fatal("valid range text should parse")
	}
	if want := image.Rect(2, 3, 5, 6); got != want {
		t.Fatalf("range rect mismatch: want %v got %v", want, got)
	}

	reversed, ok := parseRangePickRect(img, "6,7,1,2")
	if !ok {
		t.Fatal("reversed range text should parse")
	}
	if want := image.Rect(1, 2, 7, 8); reversed != want {
		t.Fatalf("reversed range rect mismatch: want %v got %v", want, reversed)
	}

	clamped, ok := parseRangePickRect(img, "8,6,20,20")
	if !ok {
		t.Fatal("out-of-bounds range should clamp to image")
	}
	if want := image.Rect(8, 6, 10, 8); clamped != want {
		t.Fatalf("clamped range rect mismatch: want %v got %v", want, clamped)
	}
}

func TestAutoPickModesLimitedToSmartAndSeedOptimize(t *testing.T) {
	if len(pickModeOptions) != 2 {
		t.Fatalf("expected only 2 pick modes, got %v", pickModeOptions)
	}
	for _, mode := range []string{autoPickModeSmart, autoPickModeSeedOptimize} {
		if !supportedAutoPickMode(mode) || !validPickMode(mode) {
			t.Fatalf("mode %q should be supported", mode)
		}
	}
	for _, oldMode := range []string{"随机取点", "轮廓取点", "高亮取点", "高饱和取点", "颜色分类轮廓", "颜色分类随机"} {
		if supportedAutoPickMode(oldMode) || validPickMode(oldMode) {
			t.Fatalf("old mode %q should be removed", oldMode)
		}
	}

	cfg := normalizeUserConfig(UserConfig{PickMode: "轮廓取点"})
	if cfg.PickMode != autoPickModeSmart {
		t.Fatalf("legacy pick mode should normalize to smart mode, got %q", cfg.PickMode)
	}
	if got := defaultUserConfig().PickMode; got != autoPickModeSmart {
		t.Fatalf("default pick mode mismatch: want %q got %q", autoPickModeSmart, got)
	}
}
