package main

import (
	"image"
	"path/filepath"
	"strconv"
	"strings"
)

// parseRangeCropRect 解析范围坐标框中的 "x1,y1,x2,y2" 并裁剪到图像范围内。
func parseRangeCropRect(img image.Image, rangeText string) (image.Rectangle, bool) {
	if img == nil {
		return image.Rectangle{}, false
	}
	parts := strings.Split(strings.TrimSpace(rangeText), ",")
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
	return normalizeCropRect(img, values[0], values[1], values[2], values[3])
}

// normalizeCropRect 校正坐标顺序，与图像边界求交，并返回有效裁剪矩形。
func normalizeCropRect(img image.Image, x1, y1, x2, y2 int) (image.Rectangle, bool) {
	if img == nil {
		return image.Rectangle{}, false
	}
	minX, maxX := min(x1, x2), max(x1, x2)
	minY, maxY := min(y1, y2), max(y1, y2)
	rect := image.Rect(minX, minY, maxX, maxY).Intersect(img.Bounds())
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return image.Rectangle{}, false
	}
	return rect, true
}

// resolveCropRect 优先使用当前范围坐标框，坐标无效时回退到手动框选矩形。
func resolveCropRect(img image.Image, rangeText string, marks []MarkRect) (image.Rectangle, bool) {
	if img == nil {
		return image.Rectangle{}, false
	}
	if rect, ok := parseRangeCropRect(img, rangeText); ok {
		return rect, true
	}
	if len(marks) > 0 {
		mark := normalizeMarkRect(marks[0])
		return normalizeCropRect(img, mark.X1, mark.Y1, mark.X2, mark.Y2)
	}
	return image.Rectangle{}, false
}

// defaultImageSaveName 根据当前选中的标签名生成默认保存文件名。
func defaultImageSaveName(tabTitle string) string {
	name := strings.TrimSpace(tabTitle)
	replacer := strings.NewReplacer(
		"\\", "_",
		"/", "_",
		":", "-",
		"*", "_",
		"?", "_",
		`"`, "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	name = replacer.Replace(name)
	name = strings.TrimRight(name, ". ")
	if name == "" {
		return "screenshot.png"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".bmp":
		return name
	}
	return name + ".png"
}
