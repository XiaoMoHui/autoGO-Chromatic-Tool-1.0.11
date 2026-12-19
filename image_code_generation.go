package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

func imageCodeGenerationOutput(functionName, precision, direction, format string) string {
	colors, params, code := buildImagesAPICode(functionName, precision, direction)
	if colors == "" {
		return ""
	}
	switch format {
	case "默认调用":
		return applyFormatTemplate(defaultAPIFormatTemplates()[normalizeImagesFunctionName(functionName)], map[string]string{"[参数]": params})
	case "仅参数":
		return params
	case "参数对象":
		// 参数已按函数签名生成，保留字符串内的逗号及其他内容。
		args, err := splitCodeTestArgs(params)
		if err != nil {
			return ""
		}
		return "{" + strings.Join(args, ",") + "}"
	case "颜色字符串":
		return colors
	default:
		return code
	}
}

func showImageCodeGenerationDialog(parent fyne.Window, functionName, precision, direction string, saveConfig func()) {
	if len(selectedColorPoints()) == 0 {
		dialog.ShowInformation("提示", "请先选取并勾选颜色点", parent)
		return
	}
	codeEntry := widget.NewMultiLineEntry()
	codeEntry.Wrapping = fyne.TextWrapWord
	codeEntry.TextStyle = fyne.TextStyle{Monospace: true}
	codeEntry.SetMinRowsVisible(10)
	if imageCodeTemplates == nil {
		imageCodeTemplates = normalizeImageCodeTemplates(nil, apiFormatTemplates)
	}
	templateSelect := widget.NewSelect(nil, nil)
	formatSelect := widget.NewSelect([]string{"自定义模板", "默认调用", "仅参数", "参数对象", "颜色字符串"}, nil)
	nameEntry := widget.NewEntry()
	nameEntry.SetText("QQ")
	variableEntry := widget.NewEntry()
	variableEntry.SetText("Zhaosevar")
	selectedID := ""
	selectedTemplate := func() *ImageCodeTemplate {
		for i := range imageCodeTemplates {
			if imageCodeTemplates[i].ID == selectedID {
				return &imageCodeTemplates[i]
			}
		}
		return nil
	}
	refresh := func() {
		code := ""
		if template := selectedTemplate(); template != nil {
			if formatSelect.Selected == "自定义模板" {
				code = renderImageCodeTemplate(*template, precision, direction, nameEntry.Text, variableEntry.Text)
			} else {
				code = imageCodeGenerationOutput(template.Function, precision, direction, formatSelect.Selected)
			}
		}
		codeEntry.SetText(code)
		codeDisplayShowsResult = false
		if codeDisplayEntry != nil {
			codeDisplayEntry.SetText(code)
		}
	}
	templateSelect.OnChanged = func(name string) {
		for _, template := range imageCodeTemplates {
			if template.Name == name {
				selectedID = template.ID
				break
			}
		}
		refresh()
	}
	reloadTemplates := func() {
		templateSelect.Options = nil
		for _, template := range imageCodeTemplates {
			templateSelect.Options = append(templateSelect.Options, template.Name)
		}
		if selectedTemplate() == nil {
			selectedID = ""
			if len(imageCodeTemplates) > 0 {
				selectedID = imageCodeTemplates[0].ID
			}
		}
		templateSelect.ClearSelected()
		if template := selectedTemplate(); template != nil {
			templateSelect.SetSelected(template.Name)
		}
		templateSelect.Refresh()
		refresh()
	}
	for _, template := range imageCodeTemplates {
		if template.Function == normalizeImagesFunctionName(functionName) {
			selectedID = template.ID
			break
		}
	}
	formatSelect.OnChanged = func(string) { refresh() }
	nameEntry.OnChanged = func(string) { refresh() }
	variableEntry.OnChanged = func(string) { refresh() }
	formatSelect.SetSelected("自定义模板")
	reloadTemplates()
	editButton := widget.NewButton("格式调整", func() {
		showImageTemplateEditor(parent, selectedID, saveConfig, func(id string) {
			selectedID = id
			reloadTemplates()
		})
	})
	copyButton := widget.NewButton("复制代码", func() {
		parent.Clipboard().SetContent(codeEntry.Text)
	})
	copyButton.Importance = widget.HighImportance
	controls := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("生成模板"), nil, templateSelect),
		container.NewBorder(nil, nil, widget.NewLabel("输出格式"), editButton, formatSelect),
		container.NewGridWithColumns(2, container.NewBorder(nil, nil, widget.NewLabel("名称"), nil, nameEntry), container.NewBorder(nil, nil, widget.NewLabel("变量名"), nil, variableEntry)),
		widget.NewSeparator(),
	)
	codeDialog := dialog.NewCustom("生成代码", "关闭", container.NewBorder(controls, copyButton, nil, nil, codeEntry), parent)
	codeDialog.Resize(fyne.NewSize(720, 420))
	codeDialog.Show()
}

// imageCodeSettings 是图色面板内联生成代码时使用的模板/输出设置。
type imageCodeSettings struct {
	TemplateID string
	Format     string
	Name       string
	Variable   string
}

func imageCodeTemplateByID(id string) *ImageCodeTemplate {
	for i := range imageCodeTemplates {
		if imageCodeTemplates[i].ID == id {
			return &imageCodeTemplates[i]
		}
	}
	return nil
}

func defaultImageCodeTemplate(functionName, preferredID string) *ImageCodeTemplate {
	if template := imageCodeTemplateByID(preferredID); template != nil {
		return template
	}
	normalized := normalizeImagesFunctionName(functionName)
	for i := range imageCodeTemplates {
		if imageCodeTemplates[i].Function == normalized {
			return &imageCodeTemplates[i]
		}
	}
	if len(imageCodeTemplates) > 0 {
		return &imageCodeTemplates[0]
	}
	return nil
}

func normalizeImageCodeSettings(settings imageCodeSettings, functionName string) imageCodeSettings {
	if imageCodeTemplates == nil {
		imageCodeTemplates = normalizeImageCodeTemplates(nil, apiFormatTemplates)
	}
	if strings.TrimSpace(settings.Format) == "" {
		settings.Format = "自定义模板"
	}
	if settings.Name == "" {
		settings.Name = "QQ"
	}
	if settings.Variable == "" {
		settings.Variable = "Zhaosevar"
	}
	if template := defaultImageCodeTemplate(functionName, settings.TemplateID); template != nil {
		settings.TemplateID = template.ID
	}
	return settings
}

// buildImageCodeWithSettings 根据当前取色数据和内联设置生成代码。
func buildImageCodeWithSettings(functionName, precision, direction string, settings imageCodeSettings) string {
	if imageCodeTemplates == nil {
		imageCodeTemplates = normalizeImageCodeTemplates(nil, apiFormatTemplates)
	}
	settings = normalizeImageCodeSettings(settings, functionName)
	template := imageCodeTemplateByID(settings.TemplateID)
	if template == nil {
		return ""
	}
	if settings.Format == "" || settings.Format == "自定义模板" {
		return renderImageCodeTemplate(*template, precision, direction, settings.Name, settings.Variable)
	}
	return imageCodeGenerationOutput(template.Function, precision, direction, settings.Format)
}

// showImageCodeSettingsDialog 编辑内联生成代码所用的模板、输出格式、名称和变量名。
func showImageCodeSettingsDialog(parent fyne.Window, functionName string, current imageCodeSettings, onApply func(imageCodeSettings)) {
	if imageCodeTemplates == nil {
		imageCodeTemplates = normalizeImageCodeTemplates(nil, apiFormatTemplates)
	}
	current = normalizeImageCodeSettings(current, functionName)
	selectedID := current.TemplateID

	templateSelect := widget.NewSelect(nil, nil)
	options := make([]string, 0, len(imageCodeTemplates))
	for _, template := range imageCodeTemplates {
		options = append(options, template.Name)
	}
	templateSelect.Options = options
	if template := imageCodeTemplateByID(selectedID); template != nil {
		templateSelect.SetSelected(template.Name)
	}
	templateSelect.OnChanged = func(name string) {
		for _, template := range imageCodeTemplates {
			if template.Name == name {
				selectedID = template.ID
				return
			}
		}
	}

	formatSelect := widget.NewSelect([]string{"自定义模板", "默认调用", "仅参数", "参数对象", "颜色字符串"}, nil)
	formatSelect.SetSelected(current.Format)
	nameEntry := widget.NewEntry()
	nameEntry.SetText(current.Name)
	variableEntry := widget.NewEntry()
	variableEntry.SetText(current.Variable)

	content := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("模板"), nil, templateSelect),
		container.NewBorder(nil, nil, widget.NewLabel("输出格式"), nil, formatSelect),
		container.NewGridWithColumns(2,
			container.NewBorder(nil, nil, widget.NewLabel("名称"), nil, nameEntry),
			container.NewBorder(nil, nil, widget.NewLabel("变量名"), nil, variableEntry),
		),
	)
	dialog.NewCustomConfirm("代码设置", "保存", "取消", content, func(confirmed bool) {
		if !confirmed {
			return
		}
		onApply(imageCodeSettings{
			TemplateID: selectedID,
			Format:     formatSelect.Selected,
			Name:       nameEntry.Text,
			Variable:   variableEntry.Text,
		})
	}, parent).Show()
}
