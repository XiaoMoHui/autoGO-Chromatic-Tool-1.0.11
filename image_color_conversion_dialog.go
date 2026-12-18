package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	conversionTypeColor = "多点找色"
	conversionTypeImage = "找图转换"
	conversionTypeFont  = "字库转换"
)

const colorConversionPlaceholder = `在此粘贴懒人精灵格式，例如：
(636,1230,672,1250,"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9)

或私有格式：
local a = {
{"名称",{636,1230,672,1250},"ac9476-202020","-4|0|978167-202020|12|0|5a2b2b-202020",0,0.9} ;
}`

const imageConversionPlaceholder = `在此粘贴懒人精灵找图格式，例如：
后收获 = {"后收获", 157, 284, 535, 1020, "后1.png|后2.png|后3.png", 0.85, true} ;
前往结算 = {"前往结算", {476, 621, 559, 681}, "jiesuan.png", 0.83, true} ;`

const fontConversionPlaceholder = `在此粘贴懒人精灵字库格式，例如：
关闭计分板 = {"关闭计分板" , 28 , {622 , 673 , 717 , 714} , "关" , "99acb4-303030" , 0.9 , 10 , 10} ,
已准备 = {"已准备" , 28 , {603,516,679,576} , "已准备" , "4f575c-151515" , 0.8 , 10 , 10} ,`

func showImageColorConversionDialog(parent fyne.Window) {
	inputEntry := widget.NewMultiLineEntry()
	inputEntry.Wrapping = fyne.TextWrapWord
	inputEntry.TextStyle = fyne.TextStyle{Monospace: true}
	inputEntry.SetMinRowsVisible(10)

	outputEntry := widget.NewMultiLineEntry()
	outputEntry.Wrapping = fyne.TextWrapWord
	outputEntry.TextStyle = fyne.TextStyle{Monospace: true}
	outputEntry.SetMinRowsVisible(12)
	outputEntry.SetPlaceHolder("转换结果将显示在这里")

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord

	updateModeUI := func(mode string) {
		outputEntry.SetText("")
		switch mode {
		case conversionTypeImage:
			inputEntry.SetPlaceHolder(imageConversionPlaceholder)
			statusLabel.SetText("找图转换：懒人格式为 {名称, 坐标/范围, 图片, 置信度, 是否灰度}，生成 Imagecfg（是否透明图默认 false、屏幕 ID 默认 0）；支持数组、表格、多行变量并保留变量名。")
		case conversionTypeFont:
			inputEntry.SetPlaceHolder(fontConversionPlaceholder)
			statusLabel.SetText("字库转换：懒人格式为 {备注名称, 字库句柄, 坐标/范围, 查找文本, 二值化颜色, 置信度, 附加参数...}，最后两个参数忽略；生成 Fontcfg（屏幕 ID 默认 0）；支持数组、表格、多行变量并保留变量名。")
		default:
			inputEntry.SetPlaceHolder(colorConversionPlaceholder)
			statusLabel.SetText("多点找色：支持官方调用、Lua 数组（→ Go 切片）、Lua 表格（→ Go map）、变量（→ Go 变量）；坐标支持 {x1,y1,x2,y2} 与平铺写法；多条支持逗号 , 或分号 ; 分隔（可混用），多行变量赋值保留变量名（含中文）。")
		}
	}

	typeSelect := widget.NewSelect([]string{conversionTypeColor, conversionTypeImage, conversionTypeFont}, func(selected string) {
		updateModeUI(selected)
	})

	var convert func()
	convert = func() {
		var (
			result lazyElfConversion
			err    error
		)
		switch typeSelect.Selected {
		case conversionTypeImage:
			result, err = convertLazyElfImageConfig(inputEntry.Text)
		case conversionTypeFont:
			result, err = convertLazyElfFontConfig(inputEntry.Text)
		default:
			result, err = convertLazyElfColorConfig(inputEntry.Text)
		}
		if err != nil {
			statusLabel.SetText("转换失败：" + err.Error())
			outputEntry.SetText("")
			return
		}
		statusLabel.SetText("转换成功：" + result.Kind)
		outputEntry.SetText(result.Code)
	}

	typeSelect.SetSelected(conversionTypeColor)
	if typeSelect.Selected == "" {
		updateModeUI(conversionTypeColor)
	}

	convertButton := widget.NewButtonWithIcon("转换", theme.ConfirmIcon(), convert)
	convertButton.Importance = widget.HighImportance
	copyButton := widget.NewButtonWithIcon("复制结果", theme.ContentCopyIcon(), func() {
		if strings.TrimSpace(outputEntry.Text) == "" {
			return
		}
		parent.Clipboard().SetContent(outputEntry.Text)
		statusLabel.SetText("已复制转换结果到剪贴板。")
	})
	copyButton.Importance = widget.MediumImportance
	closeButton := widget.NewButton("关闭", func() {
		if colorConversionDialog != nil {
			colorConversionDialog.Hide()
		}
	})

	inputBlock := container.NewBorder(widget.NewLabel("懒人精灵格式"), nil, nil, nil, inputEntry)
	outputBlock := container.NewBorder(widget.NewLabel("AutoGo 格式"), nil, nil, nil, outputEntry)
	body := container.NewVSplit(
		container.NewBorder(nil, nil, nil, nil, container.NewVBox(inputBlock, statusLabel)),
		outputBlock,
	)
	body.Offset = 0.42

	typeRow := container.NewHBox(widget.NewLabel("转换类型："), typeSelect)
	buttons := container.NewHBox(layout.NewSpacer(), closeButton, copyButton, convertButton)
	content := container.NewBorder(typeRow, buttons, nil, nil, body)

	if colorConversionDialog != nil {
		colorConversionDialog.Hide()
	}
	colorConversionDialog = dialog.NewCustomWithoutButtons("图色转换", content, parent)
	colorConversionDialog.Resize(fyne.NewSize(1080, 860))
	colorConversionDialog.Show()
	if parent != nil && parent.Canvas() != nil {
		parent.Canvas().Focus(inputEntry)
	}
}

var colorConversionDialog *dialog.CustomDialog
