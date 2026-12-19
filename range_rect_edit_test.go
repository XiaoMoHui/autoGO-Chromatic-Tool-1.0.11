package main

import (
	"image"
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	fynetest "fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestRectHandleAt(t *testing.T) {
	rect := MarkRect{X1: 10, Y1: 20, X2: 110, Y2: 220}
	tests := []struct {
		name string
		x, y int
		want rectHandle
	}{
		{"top-left corner", 10, 20, rectHandleTopLeft},
		{"top-right corner", 110, 20, rectHandleTopRight},
		{"bottom-right corner", 110, 220, rectHandleBottomRight},
		{"bottom-left corner", 10, 220, rectHandleBottomLeft},
		{"top edge", 60, 20, rectHandleTop},
		{"bottom edge", 60, 220, rectHandleBottom},
		{"left edge", 10, 120, rectHandleLeft},
		{"right edge", 110, 120, rectHandleRight},
		{"interior moves", 60, 120, rectHandleMove},
		{"outside", 0, 120, rectHandleNone},
		{"far below", 60, 300, rectHandleNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rectHandleAt(rect, tt.x, tt.y, 6); got != tt.want {
				t.Fatalf("rectHandleAt(%d,%d) = %v, want %v", tt.x, tt.y, got, tt.want)
			}
		})
	}
}

func TestApplyRectDragResizeAndMove(t *testing.T) {
	bounds := image.Rect(0, 0, 200, 200)
	start := MarkRect{X1: 20, Y1: 30, X2: 120, Y2: 130}

	tests := []struct {
		name     string
		handle   rectHandle
		startX   int
		startY   int
		mouseX   int
		mouseY   int
		wantRect MarkRect
	}{
		{
			name: "resize right edge", handle: rectHandleRight,
			startX: 120, startY: 80, mouseX: 140, mouseY: 90,
			wantRect: MarkRect{X1: 20, Y1: 30, X2: 140, Y2: 130},
		},
		{
			name: "resize bottom-right corner", handle: rectHandleBottomRight,
			startX: 120, startY: 130, mouseX: 150, mouseY: 160,
			wantRect: MarkRect{X1: 20, Y1: 30, X2: 150, Y2: 160},
		},
		{
			name: "resize top-left corner clamped to image", handle: rectHandleTopLeft,
			startX: 20, startY: 30, mouseX: -40, mouseY: -50,
			wantRect: MarkRect{X1: 0, Y1: 0, X2: 120, Y2: 130},
		},
		{
			name: "resize left edge keeps min width", handle: rectHandleLeft,
			startX: 20, startY: 80, mouseX: 300, mouseY: 80,
			wantRect: MarkRect{X1: 119, Y1: 30, X2: 120, Y2: 130},
		},
		{
			name: "resize right edge clamped to max", handle: rectHandleRight,
			startX: 120, startY: 80, mouseX: 500, mouseY: 80,
			wantRect: MarkRect{X1: 20, Y1: 30, X2: 199, Y2: 130},
		},
		{
			name: "move inside", handle: rectHandleMove,
			startX: 60, startY: 80, mouseX: 80, mouseY: 100,
			wantRect: MarkRect{X1: 40, Y1: 50, X2: 140, Y2: 150},
		},
		{
			name: "move clamped at right bottom", handle: rectHandleMove,
			startX: 60, startY: 80, mouseX: 300, mouseY: 300,
			wantRect: MarkRect{X1: 99, Y1: 99, X2: 199, Y2: 199},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := applyRectDrag(start, tt.handle, tt.startX, tt.startY, tt.mouseX, tt.mouseY, bounds)
			if got.X1 != tt.wantRect.X1 || got.Y1 != tt.wantRect.Y1 || got.X2 != tt.wantRect.X2 || got.Y2 != tt.wantRect.Y2 {
				t.Fatalf("applyRectDrag() = %d,%d,%d,%d, want %d,%d,%d,%d",
					got.X1, got.Y1, got.X2, got.Y2,
					tt.wantRect.X1, tt.wantRect.Y1, tt.wantRect.X2, tt.wantRect.Y2)
			}
		})
	}
}

func TestImageViewerDragsRangeRectBorderAndInterior(t *testing.T) {
	fynetest.NewTempApp(t)

	oldRectCoordEntry := rectCoordEntry
	oldImageViewer := imageViewer
	t.Cleanup(func() {
		rectCoordEntry = oldRectCoordEntry
		imageViewer = oldImageViewer
	})

	rectCoordEntry = widget.NewEntry()
	viewer := NewImageViewer()
	viewer.SetImage(image.NewNRGBA(image.Rect(0, 0, 200, 200)))
	viewer.markRects = []MarkRect{{X1: 20, Y1: 30, X2: 120, Y2: 130, Color: color.NRGBA{R: 255, A: 255}}}
	viewer.manualRectSelected = true
	imageViewer = viewer
	rectCoordEntry.SetText("20,30,120,130")

	mouseEvent := func(x, y int) *desktop.MouseEvent {
		return &desktop.MouseEvent{
			PointEvent: fyne.PointEvent{
				Position:         fyne.NewPos(float32(x), float32(y)),
				AbsolutePosition: fyne.NewPos(float32(x), float32(y)),
			},
			Button: desktop.MouseButtonPrimary,
		}
	}

	// 拖动右边框：只改变 X2
	viewer.MouseDown(mouseEvent(120, 80))
	if viewer.dragMode != imageDragRectResize || viewer.rectEditHandle != rectHandleRight {
		t.Fatalf("expected right-edge resize drag, got mode=%v handle=%v", viewer.dragMode, viewer.rectEditHandle)
	}
	viewer.MouseMoved(mouseEvent(140, 90))
	viewer.MouseUp(mouseEvent(140, 90))
	if rect := viewer.markRects[0]; rect.X1 != 20 || rect.Y1 != 30 || rect.X2 != 140 || rect.Y2 != 130 {
		t.Fatalf("resize right edge result = %+v", rect)
	}
	if rectCoordEntry.Text != "20,30,140,130" {
		t.Fatalf("range text after resize = %q", rectCoordEntry.Text)
	}

	// 拖动内部：整体平移
	viewer.MouseDown(mouseEvent(70, 80))
	if viewer.dragMode != imageDragRectMove {
		t.Fatalf("expected interior move drag, got mode=%v", viewer.dragMode)
	}
	viewer.MouseMoved(mouseEvent(80, 95))
	viewer.MouseUp(mouseEvent(80, 95))
	if rect := viewer.markRects[0]; rect.X1 != 30 || rect.Y1 != 45 || rect.X2 != 150 || rect.Y2 != 145 {
		t.Fatalf("move interior result = %+v", rect)
	}

	// 拖动左上角：调整 X1、Y1
	viewer.MouseDown(mouseEvent(30, 45))
	if viewer.dragMode != imageDragRectResize || viewer.rectEditHandle != rectHandleTopLeft {
		t.Fatalf("expected top-left resize drag, got mode=%v handle=%v", viewer.dragMode, viewer.rectEditHandle)
	}
	viewer.MouseMoved(mouseEvent(25, 35))
	viewer.MouseUp(mouseEvent(25, 35))
	if rect := viewer.markRects[0]; rect.X1 != 25 || rect.Y1 != 35 || rect.X2 != 150 || rect.Y2 != 145 {
		t.Fatalf("resize corner result = %+v", rect)
	}

	// 拖出图像边界时限制在图像范围内
	viewer.MouseDown(mouseEvent(150, 90))
	viewer.MouseMoved(mouseEvent(500, 90))
	viewer.MouseUp(mouseEvent(500, 90))
	if rect := viewer.markRects[0]; rect.X2 != 199 || rect.Y2 != 145 {
		t.Fatalf("resize beyond bounds result = %+v", rect)
	}
	if rectCoordEntry.Text != "25,35,199,145" {
		t.Fatalf("range text after clamped resize = %q", rectCoordEntry.Text)
	}
}

func TestRangeSelectModeTakesPriorityOverRectEditing(t *testing.T) {
	fynetest.NewTempApp(t)

	viewer := NewImageViewer()
	viewer.SetImage(image.NewNRGBA(image.Rect(0, 0, 200, 200)))
	viewer.markRects = []MarkRect{{X1: 20, Y1: 30, X2: 120, Y2: 130, Color: color.NRGBA{R: 255, A: 255}}}
	viewer.manualRectSelected = true
	viewer.SetRangeSelectMode(true)

	viewer.MouseDown(&desktop.MouseEvent{
		PointEvent: fyne.PointEvent{Position: fyne.NewPos(120, 80)},
		Button:     desktop.MouseButtonPrimary,
	})
	if viewer.dragMode != imageDragRange {
		t.Fatalf("range select mode should win over rect editing, got mode=%v", viewer.dragMode)
	}
}
