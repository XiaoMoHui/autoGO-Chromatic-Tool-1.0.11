package main

import (
	"image"
	"image/color"
	"testing"
)

func TestParseRangeCropRect(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 12))

	cases := []struct {
		name string
		text string
		want image.Rectangle
		ok   bool
	}{
		{name: "normal", text: "2,3,8,9", want: image.Rect(2, 3, 8, 9), ok: true},
		{name: "reversed", text: "8,9,2,3", want: image.Rect(2, 3, 8, 9), ok: true},
		{name: "with spaces", text: " 2 , 3 , 8 , 9 ", want: image.Rect(2, 3, 8, 9), ok: true},
		{name: "clamped", text: "-5,-5,100,100", want: image.Rect(0, 0, 20, 12), ok: true},
		{name: "partly outside", text: "15,8,30,20", want: image.Rect(15, 8, 20, 12), ok: true},
		{name: "default empty range", text: "0,0,0,0", ok: false},
		{name: "zero width", text: "5,2,5,9", ok: false},
		{name: "out of bounds", text: "30,30,40,40", ok: false},
		{name: "wrong count", text: "1,2,3", ok: false},
		{name: "not numbers", text: "a,b,c,d", ok: false},
		{name: "empty", text: "", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseRangeCropRect(img, tc.text)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (rect=%v)", ok, tc.ok, got)
			}
			if ok && got != tc.want {
				t.Fatalf("rect = %v, want %v", got, tc.want)
			}
		})
	}

	if _, ok := parseRangeCropRect(nil, "0,0,5,5"); ok {
		t.Fatal("nil image should not produce a crop rect")
	}
}

func TestResolveCropRectFallback(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 30, 20))
	marks := []MarkRect{{X1: 4, Y1: 5, X2: 14, Y2: 13}}

	got, ok := resolveCropRect(img, "2,2,8,8", marks)
	if !ok || got != image.Rect(2, 2, 8, 8) {
		t.Fatalf("range text should take priority, got %v ok=%v", got, ok)
	}

	got, ok = resolveCropRect(img, defaultRangeText, marks)
	if !ok || got != image.Rect(4, 5, 14, 13) {
		t.Fatalf("expected fallback to mark rect, got %v ok=%v", got, ok)
	}

	// Reversed mark rectangle should be normalized.
	got, ok = resolveCropRect(img, "", []MarkRect{{X1: 12, Y1: 10, X2: 3, Y2: 2}})
	if !ok || got != image.Rect(3, 2, 12, 10) {
		t.Fatalf("expected normalized mark rect, got %v ok=%v", got, ok)
	}

	if _, ok := resolveCropRect(img, "", []MarkRect{{X1: 25, Y1: 15, X2: 30, Y2: 20}}); !ok {
		t.Fatal("mark rect inside bounds should be valid")
	}
	if _, ok := resolveCropRect(img, "", []MarkRect{{X1: 30, Y1: 20, X2: 40, Y2: 30}}); ok {
		t.Fatal("mark rect completely outside bounds should be invalid")
	}
	if _, ok := resolveCropRect(img, defaultRangeText, nil); ok {
		t.Fatal("no range and no marks should be invalid")
	}
	if _, ok := resolveCropRect(nil, "0,0,5,5", marks); ok {
		t.Fatal("nil image should be invalid")
	}
}

func TestCropImageWithResolvedRange(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: uint8(x + y), A: 255})
		}
	}

	rect, ok := parseRangeCropRect(src, "2,1,6,4")
	if !ok {
		t.Fatal("expected valid crop rect")
	}
	cropped := cropImage(src, rect)
	if got := cropped.Bounds(); got != image.Rect(0, 0, 4, 3) {
		t.Fatalf("cropped bounds = %v, want 4x3", got)
	}
	if got := cropped.At(0, 0); got != src.At(2, 1) {
		t.Fatalf("cropped (0,0) = %v, want source (2,1) = %v", got, src.At(2, 1))
	}
	if got := cropped.At(3, 2); got != src.At(5, 3) {
		t.Fatalf("cropped (3,2) = %v, want source (5,3) = %v", got, src.At(5, 3))
	}
}

func TestDefaultImageSaveName(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{title: "裁剪_15:04:05", want: "裁剪_15-04-05.png"},
		{title: "15:04:05", want: "15-04-05.png"},
		{title: "screenshot.png", want: "screenshot.png"},
		{title: "photo.JPG", want: "photo.JPG"},
		{title: "a/b\\c*d?e", want: "a_b_c_d_e.png"},
		{title: "  ", want: "screenshot.png"},
		{title: "", want: "screenshot.png"},
	}
	for _, tc := range cases {
		if got := defaultImageSaveName(tc.title); got != tc.want {
			t.Errorf("defaultImageSaveName(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}
