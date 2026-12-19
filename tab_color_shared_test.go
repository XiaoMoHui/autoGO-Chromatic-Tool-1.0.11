package main

import (
	"image"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

func TestSharedColorPointsAcrossTabsAndIndependentSwitch(t *testing.T) {
	previousTabDataMap := tabDataMap
	previousSharedTabData := sharedTabData
	previousCurrentTab := currentTab
	previousImageViewer := imageViewer
	previousColorPoints := colorPoints
	previousCodeDisplayEntry := codeDisplayEntry
	previousSelectColorToolTab := selectColorToolTab
	previousIndependentColorCheck := independentColorCheck
	defer func() {
		tabDataMap = previousTabDataMap
		sharedTabData = previousSharedTabData
		currentTab = previousCurrentTab
		imageViewer = previousImageViewer
		colorPoints = previousColorPoints
		codeDisplayEntry = previousCodeDisplayEntry
		selectColorToolTab = previousSelectColorToolTab
		independentColorCheck = previousIndependentColorCheck
	}()

	tabDataMap = map[*container.TabItem]*TabData{}
	sharedTabData = &TabData{}
	selectColorToolTab = nil
	independentColorCheck = nil
	codeDisplayEntry = widget.NewMultiLineEntry()

	viewerA := NewImageViewer()
	viewerA.SetImage(image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	viewerB := NewImageViewer()
	viewerB.SetImage(image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	tabA := container.NewTabItem("A", widget.NewLabel(""))
	tabB := container.NewTabItem("B", widget.NewLabel(""))
	tabDataMap[tabA] = &TabData{imageViewer: viewerA}
	tabDataMap[tabB] = &TabData{imageViewer: viewerB}

	// 截图A取色后切到截图B：共享模式应保留同一份取色数据
	currentTab = tabA
	imageViewer = viewerA
	colorPoints = []ColorPoint{{ID: 0, Position: "1, 1", Color: "#112233", Selected: true}}
	saveCurrentTabData()

	restoreTabData(tabB)
	if len(colorPoints) != 1 || colorPoints[0].Position != "1, 1" {
		t.Fatalf("shared mode should keep color points across tabs, got %#v", colorPoints)
	}
	if len(viewerB.markPoints) != 1 {
		t.Fatalf("shared color points should be drawn on tab B image, got %#v", viewerB.markPoints)
	}

	// 截图B开启独立取色数据后，修改不影响共享数据
	currentTab = tabB
	handleIndependentColorToggle(true)
	if !tabDataMap[tabB].independentColor {
		t.Fatal("tab B should switch to independent color data")
	}
	colorPoints = append(colorPoints, ColorPoint{ID: 1, Position: "2, 2", Color: "#445566", Selected: true})
	saveCurrentTabData()

	restoreTabData(tabA)
	if len(colorPoints) != 1 {
		t.Fatalf("independent tab B should not change shared points, got %#v", colorPoints)
	}

	restoreTabData(tabB)
	if len(colorPoints) != 2 {
		t.Fatalf("independent tab B should restore its own points, got %#v", colorPoints)
	}

	// 取消独立后，当前数据写回共享区，截图A也能看到
	currentTab = tabB
	handleIndependentColorToggle(false)
	if tabDataMap[tabB].independentColor {
		t.Fatal("tab B should switch back to shared color data")
	}
	restoreTabData(tabA)
	if len(colorPoints) != 2 {
		t.Fatalf("shared points should include tab B data after leaving independent mode, got %#v", colorPoints)
	}
}
