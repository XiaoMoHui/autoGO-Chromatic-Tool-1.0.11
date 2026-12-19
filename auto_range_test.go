package main

import (
	"image"
	"testing"

	fynetest "fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestCalculateAutoRectUsesConfiguredPadding(t *testing.T) {
	oldColorPoints := colorPoints
	oldImageViewer := imageViewer
	t.Cleanup(func() {
		colorPoints = oldColorPoints
		imageViewer = oldImageViewer
	})

	viewer := NewImageViewer()
	viewer.SetImage(image.NewNRGBA(image.Rect(0, 0, 200, 200)))
	imageViewer = viewer
	colorPoints = []ColorPoint{
		{ID: 0, Position: "40, 50", Color: "#111111", Selected: true},
		{ID: 1, Position: "60, 50", Color: "#222222", Selected: true},
	}

	want := "20,30,80,70"
	if got := calculateAutoRect(); got != want {
		t.Fatalf("calculateAutoRect() = %q, want %q", got, want)
	}
}

func TestAutoRangeToggleControlsRangeUpdates(t *testing.T) {
	fynetest.NewTempApp(t)

	oldColorPoints := colorPoints
	oldImageViewer := imageViewer
	oldRectCoordEntry := rectCoordEntry
	oldRefreshColorList := refreshColorList
	oldAutoRangeEnabled := autoRangeEnabled
	t.Cleanup(func() {
		colorPoints = oldColorPoints
		imageViewer = oldImageViewer
		rectCoordEntry = oldRectCoordEntry
		refreshColorList = oldRefreshColorList
		autoRangeEnabled = oldAutoRangeEnabled
	})

	rectCoordEntry = widget.NewEntry()
	rectCoordEntry.SetText("9,9,9,9")
	refreshColorList = func() {}

	viewer := NewImageViewer()
	viewer.SetImage(image.NewNRGBA(image.Rect(0, 0, 200, 200)))
	imageViewer = viewer
	colorPoints = nil

	autoRangeEnabled = false
	viewer.AddPoint(40, 50, nil)
	if rectCoordEntry.Text != "9,9,9,9" {
		t.Fatalf("range changed while auto range disabled: got %q", rectCoordEntry.Text)
	}

	autoRangeEnabled = true
	viewer.AddPoint(60, 50, nil)
	if rectCoordEntry.Text != "20,30,80,70" {
		t.Fatalf("range not updated with larger padding: got %q", rectCoordEntry.Text)
	}
}
