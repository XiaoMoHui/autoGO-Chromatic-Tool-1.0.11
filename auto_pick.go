package main

import (
	"image"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	autoPickModeSmart        = "智能取色"
	autoPickModeSeedOptimize = "根据首点优化取色"
	defaultAutoPickCount     = 20

	// maxPickSamples 限制特征扫描的采样点数量，避免大图全像素扫描过慢。
	maxPickSamples        = 100000
	pickCandidatesPerCell = 3
)

const pickMaxRGBDistance = 441.6729559300637

type autoPickRequest struct {
	Image       image.Image
	Rect        image.Rectangle
	Count       int
	Mode        string
	MinDistance int
	Seed        image.Point
	HasSeed     bool
}

type pickSample struct {
	Point image.Point
	R     uint8
	G     uint8
	B     uint8
	A     uint8
	Class int
}

type pickFeature struct {
	Point      image.Point
	Class      int
	Edge       float64
	Corner     float64
	Contrast   float64
	Saturation float64
	Rarity     float64
	R          uint8
	G          uint8
	B          uint8
}

type pickCandidate struct {
	Point   image.Point
	Quality float64
	Class   int
}

type pickCellKey struct {
	X int
	Y int
}

type pickPixelReader func(x, y int) (r, g, b, a uint8)

func autoPickPoints(req autoPickRequest) []image.Point {
	rect := normalizePickRect(req.Image, req.Rect)
	if rect.Empty() || req.Count <= 0 {
		return nil
	}

	minDistance := req.MinDistance
	if minDistance <= 0 {
		minDistance = estimatePickMinDistance(rect, req.Count)
	}

	switch req.Mode {
	case autoPickModeSmart:
		return pickSmartPoints(req.Image, rect, req.Count, minDistance)
	case autoPickModeSeedOptimize:
		if !req.HasSeed {
			return nil
		}
		return pickSeedOptimizedPoints(req.Image, rect, req.Seed, req.Count, minDistance)
	default:
		return nil
	}
}

func supportedAutoPickMode(mode string) bool {
	switch mode {
	case autoPickModeSmart, autoPickModeSeedOptimize:
		return true
	default:
		return false
	}
}

func parsePickCount(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return defaultAutoPickCount
	}

	var digits strings.Builder
	for _, r := range text {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
			continue
		}
		if digits.Len() > 0 {
			break
		}
	}
	if digits.Len() == 0 {
		return defaultAutoPickCount
	}

	count, err := strconv.Atoi(digits.String())
	if err != nil {
		return defaultAutoPickCount
	}
	return count
}

func normalizePickRect(img image.Image, rect image.Rectangle) image.Rectangle {
	if img == nil {
		return image.Rectangle{}
	}

	minX := min(rect.Min.X, rect.Max.X)
	minY := min(rect.Min.Y, rect.Max.Y)
	maxX := max(rect.Min.X, rect.Max.X)
	maxY := max(rect.Min.Y, rect.Max.Y)
	normalized := image.Rect(minX, minY, maxX, maxY).Intersect(img.Bounds())
	if normalized.Dx() <= 0 || normalized.Dy() <= 0 {
		return image.Rectangle{}
	}
	return normalized
}

func inclusivePickRect(x1, y1, x2, y2 int) image.Rectangle {
	minX := min(x1, x2)
	minY := min(y1, y2)
	maxX := max(x1, x2)
	maxY := max(y1, y2)
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

// parseRangePickRect 解析范围输入框中的 "x1,y1,x2,y2"（x2/y2 为闭区间），
// 并裁剪到图像范围内。默认的 "0,0,0,0" 视为未设置范围。
func parseRangePickRect(img image.Image, text string) (image.Rectangle, bool) {
	if img == nil {
		return image.Rectangle{}, false
	}
	text = strings.TrimSpace(text)
	if text == "" || text == defaultRangeText {
		return image.Rectangle{}, false
	}
	parts := strings.Split(text, ",")
	if len(parts) != 4 {
		return image.Rectangle{}, false
	}
	values := [4]int{}
	for i, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return image.Rectangle{}, false
		}
		values[i] = value
	}
	rect := normalizePickRect(img, inclusivePickRect(values[0], values[1], values[2], values[3]))
	if rect.Empty() {
		return image.Rectangle{}, false
	}
	return rect, true
}

func pointDistanceOK(points []image.Point, p image.Point, minDistance int) bool {
	if minDistance <= 0 {
		return true
	}

	minDistanceSquared := minDistance * minDistance
	for _, point := range points {
		dx := p.X - point.X
		dy := p.Y - point.Y
		if dx*dx+dy*dy < minDistanceSquared {
			return false
		}
	}
	return true
}

func estimatePickMinDistance(rect image.Rectangle, count int) int {
	if count <= 0 || rect.Empty() {
		return 3
	}

	area := rect.Dx() * rect.Dy()
	if area <= 0 {
		return 3
	}

	distance := int(math.Sqrt(float64(area)/float64(count)) / 2)
	if distance < 3 {
		return 3
	}
	return distance
}

func pickColorBucketFromRGB(r, g, b uint8) int {
	return int(r/32)<<6 | int(g/32)<<3 | int(b/32)
}

func pickColorBucketAt(img image.Image, x, y int) (int, bool) {
	r, g, b, a := img.At(x, y).RGBA()
	if uint8(a>>8) < 32 {
		return 0, false
	}
	return pickColorBucketFromRGB(uint8(r>>8), uint8(g>>8), uint8(b>>8)), true
}

func newPickPixelReader(img image.Image) pickPixelReader {
	switch m := img.(type) {
	case *image.NRGBA:
		bounds := m.Bounds()
		pix := m.Pix
		stride := m.Stride
		return func(x, y int) (uint8, uint8, uint8, uint8) {
			i := (y-bounds.Min.Y)*stride + (x-bounds.Min.X)*4
			return pix[i], pix[i+1], pix[i+2], pix[i+3]
		}
	case *image.RGBA:
		bounds := m.Bounds()
		pix := m.Pix
		stride := m.Stride
		return func(x, y int) (uint8, uint8, uint8, uint8) {
			i := (y-bounds.Min.Y)*stride + (x-bounds.Min.X)*4
			return pix[i], pix[i+1], pix[i+2], pix[i+3]
		}
	case *image.Gray:
		bounds := m.Bounds()
		pix := m.Pix
		stride := m.Stride
		return func(x, y int) (uint8, uint8, uint8, uint8) {
			v := pix[(y-bounds.Min.Y)*stride+(x-bounds.Min.X)]
			return v, v, v, 255
		}
	}

	return func(x, y int) (uint8, uint8, uint8, uint8) {
		r, g, b, a := img.At(x, y).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)
	}
}

func rgbPickDistance(r1, g1, b1, r2, g2, b2 uint8) float64 {
	dr := float64(r1) - float64(r2)
	dg := float64(g1) - float64(g2)
	db := float64(b1) - float64(b2)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func samplePickPixels(read pickPixelReader, rect image.Rectangle, maxSamples int) []pickSample {
	area := rect.Dx() * rect.Dy()
	if area <= 0 {
		return nil
	}
	if maxSamples < 1 {
		maxSamples = 1
	}

	step := 1
	if area > maxSamples {
		step = int(math.Ceil(math.Sqrt(float64(area) / float64(maxSamples))))
		if step < 1 {
			step = 1
		}
	}

	samples := make([]pickSample, 0, area/(step*step)+1)
	for y := rect.Min.Y; y < rect.Max.Y; y += step {
		for x := rect.Min.X; x < rect.Max.X; x += step {
			r, g, b, a := read(x, y)
			class := 0
			if a >= 32 {
				class = pickColorBucketFromRGB(r, g, b)
			}
			samples = append(samples, pickSample{
				Point: image.Pt(x, y),
				R:     r,
				G:     g,
				B:     b,
				A:     a,
				Class: class,
			})
		}
	}
	return samples
}

func pickStructuralValues(read pickPixelReader, rect image.Rectangle, s pickSample) (edge, corner, contrast, saturation float64) {
	x, y := s.Point.X, s.Point.Y
	xm := x - 1
	if xm < rect.Min.X {
		xm = x
	}
	xp := x + 1
	if xp >= rect.Max.X {
		xp = x
	}
	ym := y - 1
	if ym < rect.Min.Y {
		ym = y
	}
	yp := y + 1
	if yp >= rect.Max.Y {
		yp = y
	}

	lr, lg, lb, _ := read(xm, y)
	rr, rg, rb, _ := read(xp, y)
	ur, ug, ub, _ := read(x, ym)
	dr, dg, db, _ := read(x, yp)

	gradX := rgbPickDistance(lr, lg, lb, rr, rg, rb) / pickMaxRGBDistance
	gradY := rgbPickDistance(ur, ug, ub, dr, dg, db) / pickMaxRGBDistance
	edge = math.Hypot(gradX, gradY)
	if edge > 1 {
		edge = 1
	}
	corner = math.Min(gradX, gradY)
	if corner > 1 {
		corner = 1
	}

	avgR := uint8((float64(lr) + float64(rr) + float64(ur) + float64(dr)) / 4)
	avgG := uint8((float64(lg) + float64(rg) + float64(ug) + float64(dg)) / 4)
	avgB := uint8((float64(lb) + float64(rb) + float64(ub) + float64(db)) / 4)
	contrast = rgbPickDistance(s.R, s.G, s.B, avgR, avgG, avgB) / pickMaxRGBDistance
	if contrast > 1 {
		contrast = 1
	}

	maxValue := s.R
	if s.G > maxValue {
		maxValue = s.G
	}
	if s.B > maxValue {
		maxValue = s.B
	}
	minValue := s.R
	if s.G < minValue {
		minValue = s.G
	}
	if s.B < minValue {
		minValue = s.B
	}
	saturation = float64(maxValue-minValue) / 255
	return edge, corner, contrast, saturation
}

func computePickFeatures(read pickPixelReader, rect image.Rectangle, samples []pickSample) []pickFeature {
	classCounts := make(map[int]int, 256)
	maxCount := 0
	for _, s := range samples {
		if s.A < 32 {
			continue
		}
		classCounts[s.Class]++
		if classCounts[s.Class] > maxCount {
			maxCount = classCounts[s.Class]
		}
	}
	logMax := math.Log(float64(maxCount) + 1)

	features := make([]pickFeature, 0, len(samples))
	for _, s := range samples {
		if s.A < 32 {
			continue
		}
		edge, corner, contrast, sat := pickStructuralValues(read, rect, s)
		rarity := 0.0
		if logMax > 0 && classCounts[s.Class] > 0 {
			rarity = 1 - math.Log(float64(classCounts[s.Class])+1)/logMax
			if rarity < 0 {
				rarity = 0
			} else if rarity > 1 {
				rarity = 1
			}
		}
		features = append(features, pickFeature{
			Point:      s.Point,
			Class:      s.Class,
			Edge:       edge,
			Corner:     corner,
			Contrast:   contrast,
			Saturation: sat,
			Rarity:     rarity,
			R:          s.R,
			G:          s.G,
			B:          s.B,
		})
	}
	return features
}

func smartPickQuality(f pickFeature) float64 {
	return 0.40*f.Edge +
		0.20*f.Corner +
		0.16*f.Contrast +
		0.08*f.Saturation +
		0.16*f.Rarity*(0.45+0.55*f.Edge)
}

func bucketizePickCandidates(features []pickFeature, rect image.Rectangle, count int, qualityFn func(pickFeature) float64) (map[pickCellKey][]pickCandidate, float64) {
	cells := make(map[pickCellKey][]pickCandidate)
	area := rect.Dx() * rect.Dy()
	cellSize := int(math.Sqrt(float64(area)/float64(max(count, 1))) / 2)
	if cellSize < 2 {
		cellSize = 2
	}

	maxQuality := 0.0
	for _, f := range features {
		q := qualityFn(f)
		if q <= 0 {
			continue
		}
		if q > maxQuality {
			maxQuality = q
		}
		key := pickCellKey{
			X: (f.Point.X - rect.Min.X) / cellSize,
			Y: (f.Point.Y - rect.Min.Y) / cellSize,
		}
		list := cells[key]
		candidate := pickCandidate{Point: f.Point, Quality: q, Class: f.Class}
		if len(list) < pickCandidatesPerCell {
			list = append(list, candidate)
		} else {
			minIdx := 0
			for i := 1; i < len(list); i++ {
				if list[i].Quality < list[minIdx].Quality {
					minIdx = i
				}
			}
			if q <= list[minIdx].Quality {
				continue
			}
			list[minIdx] = candidate
		}
		cells[key] = list
	}
	return cells, maxQuality
}

func selectPickCandidates(cells map[pickCellKey][]pickCandidate, maxQuality float64, count, minDistance, area int, initial []image.Point, useColorNovelty bool, spreadWeight float64) []image.Point {
	selected := make([]image.Point, 0, count)
	selected = append(selected, initial...)
	if len(selected) >= count {
		return selected
	}

	candidates := make([]pickCandidate, 0, len(cells)*pickCandidatesPerCell)
	for _, list := range cells {
		candidates = append(candidates, list...)
	}
	if len(candidates) == 0 || maxQuality <= 0 {
		return selected
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Quality != candidates[j].Quality {
			return candidates[i].Quality > candidates[j].Quality
		}
		if candidates[i].Point.Y != candidates[j].Point.Y {
			return candidates[i].Point.Y < candidates[j].Point.Y
		}
		return candidates[i].Point.X < candidates[j].Point.X
	})

	spacing := math.Sqrt(float64(area) / float64(max(count, 1)))
	if spacing < 1 {
		spacing = 1
	}
	minDistanceSquared := float64(minDistance * minDistance)
	if spreadWeight < 0 {
		spreadWeight = 0
	} else if spreadWeight > 1 {
		spreadWeight = 1
	}

	usedPoint := make(map[image.Point]bool, len(selected))
	for _, p := range selected {
		usedPoint[p] = true
	}
	classCount := make(map[int]int)

	for len(selected) < count {
		bestStrict := -1
		bestRelaxed := -1
		bestStrictScore := -1.0
		bestRelaxedScore := -1.0

		for i, candidate := range candidates {
			if usedPoint[candidate.Point] {
				continue
			}

			nearestSquared := math.MaxFloat64
			for _, sp := range selected {
				dx := float64(candidate.Point.X - sp.X)
				dy := float64(candidate.Point.Y - sp.Y)
				d := dx*dx + dy*dy
				if d < nearestSquared {
					nearestSquared = d
				}
			}

			spatial := 1.0
			if len(selected) > 0 && nearestSquared < math.MaxFloat64 {
				nearest := math.Sqrt(nearestSquared)
				spatial = nearest / (nearest + spacing*0.75)
			}

			q := candidate.Quality / maxQuality
			if q > 1 {
				q = 1
			}
			novelty := 1.0
			if useColorNovelty {
				novelty = 1.0 / (1.0 + 0.6*float64(classCount[candidate.Class]))
			}
			spatialFactor := 0.08 + 0.92*spatial
			spatialFactor = (1 - spreadWeight) + spreadWeight*spatialFactor
			score := math.Pow(q+0.02, 0.85) * spatialFactor * novelty

			if minDistance <= 0 || nearestSquared >= minDistanceSquared {
				if score > bestStrictScore {
					bestStrictScore = score
					bestStrict = i
				}
			} else if score > bestRelaxedScore {
				bestRelaxedScore = score
				bestRelaxed = i
			}
		}

		pick := bestStrict
		if pick < 0 {
			pick = bestRelaxed
		}
		if pick < 0 {
			break
		}
		chosen := candidates[pick]
		selected = append(selected, chosen.Point)
		usedPoint[chosen.Point] = true
		classCount[chosen.Class]++
	}

	return selected
}

// pickRectCenter 返回范围内（含左上、不含右下）的中心点坐标。
func pickRectCenter(rect image.Rectangle) image.Point {
	return image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
}

func pickSmartPoints(img image.Image, rect image.Rectangle, count, minDistance int) []image.Point {
	if img == nil || rect.Empty() || count <= 0 {
		return nil
	}

	// 智能取色的第一个点固定取范围中心点，其余点围绕中心补充分散的特征点。
	points := []image.Point{pickRectCenter(rect)}
	if count <= 1 {
		return points
	}

	read := newPickPixelReader(img)
	samples := samplePickPixels(read, rect, maxPickSamples)
	if len(samples) == 0 {
		return appendFallbackPickPoints(points, rect, count, minDistance)
	}
	features := computePickFeatures(read, rect, samples)
	cells, maxQuality := bucketizePickCandidates(features, rect, count, smartPickQuality)

	if maxQuality > 0 && len(cells) > 0 {
		points = selectPickCandidates(cells, maxQuality, count, minDistance, rect.Dx()*rect.Dy(), points, true, 1.0)
	}
	if len(points) < count {
		points = appendFallbackPickPoints(points, rect, count, minDistance)
	}
	return points
}

func pickSeedOptimizedPoints(img image.Image, rect image.Rectangle, seed image.Point, count, minDistance int) []image.Point {
	if img == nil || rect.Empty() || count <= 0 || !seed.In(img.Bounds()) {
		return nil
	}

	read := newPickPixelReader(img)
	seedR, seedG, seedB, _ := read(seed.X, seed.Y)
	points := []image.Point{seed}
	if count <= 1 {
		return points
	}

	samples := samplePickPixels(read, rect, maxPickSamples)
	if len(samples) == 0 {
		return appendFallbackPickPoints(points, rect, count, minDistance)
	}
	features := computePickFeatures(read, rect, samples)

	diagonal := math.Hypot(float64(rect.Dx()), float64(rect.Dy()))
	geoScale := diagonal * 0.35
	if geoScale < 1 {
		geoScale = 1
	}
	geoScaleSquared := geoScale * geoScale

	qualityFn := func(f pickFeature) float64 {
		structural := 0.40*f.Edge +
			0.20*f.Corner +
			0.16*f.Contrast +
			0.10*f.Saturation +
			0.14*f.Rarity
		dx := float64(f.Point.X - seed.X)
		dy := float64(f.Point.Y - seed.Y)
		geo := math.Exp(-(dx*dx + dy*dy) / geoScaleSquared)
		colorDiff := rgbPickDistance(f.R, f.G, f.B, seedR, seedG, seedB) / pickMaxRGBDistance
		colorWeight := 0.55 + 0.45*math.Min(1, colorDiff*2.5)
		return structural * (0.20 + 0.80*geo) * colorWeight
	}

	cells, maxQuality := bucketizePickCandidates(features, rect, count, qualityFn)
	if maxQuality > 0 && len(cells) > 0 {
		points = selectPickCandidates(cells, maxQuality, count, minDistance, rect.Dx()*rect.Dy(), points, false, 0.35)
	}
	if len(points) < count {
		points = appendFallbackPickPoints(points, rect, count, minDistance)
	}
	return points
}

// appendFallbackPickPoints 在可用候选点不足时，按网格均匀补齐取色点。
func appendFallbackPickPoints(points []image.Point, rect image.Rectangle, count, minDistance int) []image.Point {
	if rect.Empty() || len(points) >= count {
		return points
	}

	area := float64(rect.Dx() * rect.Dy())
	spacing := int(math.Sqrt(area / float64(max(count, 1))))
	if spacing < 1 {
		spacing = 1
	}

	used := make(map[image.Point]bool, len(points)+count)
	for _, p := range points {
		used[p] = true
	}
	add := func(p image.Point, dist int) bool {
		if p.X < rect.Min.X || p.X >= rect.Max.X || p.Y < rect.Min.Y || p.Y >= rect.Max.Y {
			return false
		}
		if used[p] {
			return false
		}
		if !pointDistanceOK(points, p, dist) {
			return false
		}
		used[p] = true
		points = append(points, p)
		return true
	}

	stages := []int{minDistance, minDistance / 2, 0}
	for _, dist := range stages {
		if len(points) >= count {
			break
		}
		step := spacing
		if dist > 0 && step < dist {
			step = dist
		}
		if step < 1 {
			step = 1
		}
		offset := step / 2
		for y := rect.Min.Y + offset; y < rect.Max.Y && len(points) < count; y += step {
			for x := rect.Min.X + offset; x < rect.Max.X && len(points) < count; x += step {
				add(image.Pt(x, y), dist)
			}
		}
	}

	// 极端情况下（范围像素数量不足或全部被排除）扫描补齐，仍保证点不重复且落在范围内。
	for y := rect.Min.Y; y < rect.Max.Y && len(points) < count; y++ {
		for x := rect.Min.X; x < rect.Max.X && len(points) < count; x++ {
			p := image.Pt(x, y)
			if used[p] {
				continue
			}
			used[p] = true
			points = append(points, p)
		}
	}
	return points
}
