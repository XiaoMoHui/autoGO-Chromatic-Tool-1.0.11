package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	nativedialog "github.com/sqweek/dialog"
)

const defaultRainyunEndpoint = "https://cn-nb1.rains3.com"
const defaultKstoreUploadEndpoint = "https://upload.kstore.space"
const defaultKstoreAPIEndpoint = "https://api.kstore.space"

var hotUpdateDropZone fyne.CanvasObject
var hotUpdateDropHandler func([]fyne.URI)

type HotUpdateConfig struct {
	Projects             []HotUpdateProject `json:"projects"`
	SelectedProjectID    string             `json:"selected_project_id"`
	RainyunEndpoint      string             `json:"rainyun_endpoint"`
	RainyunAccessKey     string             `json:"rainyun_access_key"`
	RainyunSecretKey     string             `json:"rainyun_secret_key"`
	KstoreUploadEndpoint string             `json:"kstore_upload_endpoint"`
	KstoreAPIEndpoint    string             `json:"kstore_api_endpoint"`
	KstoreAccessToken    string             `json:"kstore_access_token"`
}

type HotUpdateProject struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Remark         string   `json:"remark"`
	LocalFilePaths []string `json:"local_file_paths"`
	ServerURL      string   `json:"server_url"`
	RainyunBucket  string   `json:"rainyun_bucket"`
	KstoreFileID   string   `json:"kstore_file_id"`
}

func defaultHotUpdateConfig() HotUpdateConfig {
	return HotUpdateConfig{
		RainyunEndpoint:      defaultRainyunEndpoint,
		KstoreUploadEndpoint: defaultKstoreUploadEndpoint,
		KstoreAPIEndpoint:    defaultKstoreAPIEndpoint,
	}
}

func normalizeHotUpdateConfig(config HotUpdateConfig) HotUpdateConfig {
	config.RainyunEndpoint = strings.TrimRight(strings.TrimSpace(config.RainyunEndpoint), "/")
	if config.RainyunEndpoint == "" {
		config.RainyunEndpoint = defaultRainyunEndpoint
	}
	config.KstoreUploadEndpoint = strings.TrimRight(strings.TrimSpace(config.KstoreUploadEndpoint), "/")
	if config.KstoreUploadEndpoint == "" {
		config.KstoreUploadEndpoint = defaultKstoreUploadEndpoint
	}
	config.KstoreAPIEndpoint = strings.TrimRight(strings.TrimSpace(config.KstoreAPIEndpoint), "/")
	if config.KstoreAPIEndpoint == "" {
		config.KstoreAPIEndpoint = defaultKstoreAPIEndpoint
	}
	projects := make([]HotUpdateProject, 0, len(config.Projects))
	seen := make(map[string]bool, len(config.Projects))
	for _, project := range config.Projects {
		project.ID = strings.TrimSpace(project.ID)
		project.Name = strings.TrimSpace(project.Name)
		project.Remark = strings.TrimSpace(project.Remark)
		project.LocalFilePaths = normalizeHotUpdateFilePaths(project.LocalFilePaths)
		project.ServerURL = strings.TrimSpace(project.ServerURL)
		project.RainyunBucket = strings.TrimSpace(project.RainyunBucket)
		project.KstoreFileID = strings.TrimSpace(project.KstoreFileID)
		if project.ID == "" || project.Name == "" || seen[project.ID] {
			continue
		}
		seen[project.ID] = true
		projects = append(projects, project)
	}
	config.Projects = projects
	for _, project := range projects {
		if project.ID == config.SelectedProjectID {
			return config
		}
	}
	config.SelectedProjectID = ""
	if len(projects) > 0 {
		config.SelectedProjectID = projects[0].ID
	}
	return config
}

func saveHotUpdateConfig(config HotUpdateConfig) error {
	saved := loadUserConfig()
	saved.HotUpdate = normalizeHotUpdateConfig(config)
	return saveUserConfig(saved)
}

func newHotUpdateContent(parent fyne.Window) fyne.CanvasObject {
	config := normalizeHotUpdateConfig(loadUserConfig().HotUpdate)
	projectOptionLabel := func(project HotUpdateProject) string {
		if project.Remark == "" {
			return project.Name
		}
		return project.Name + "（" + project.Remark + "）"
	}
	projectOptions := func() []string {
		options := make([]string, 0, len(config.Projects))
		for _, project := range config.Projects {
			options = append(options, projectOptionLabel(project))
		}
		return options
	}
	selectedProject := func() *HotUpdateProject {
		for index := range config.Projects {
			if config.Projects[index].ID == config.SelectedProjectID {
				return &config.Projects[index]
			}
		}
		return nil
	}
	save := func() {
		config = normalizeHotUpdateConfig(config)
		if err := saveHotUpdateConfig(config); err != nil {
			dialog.ShowError(err, parent)
		}
	}

	projectSelect := widget.NewSelect(projectOptions(), nil)
	projectDetails := widget.NewLabel("尚未添加项目")
	serverTarget := widget.NewCheck("上传到宝塔服务器", nil)
	rainyunTarget := widget.NewCheck("上传到雨云对象存储", nil)
	kstoreTarget := widget.NewCheck("上传到凯速存储", nil)
	fileStatus := widget.NewLabel("尚未选择文件")
	resultStatus := widget.NewLabel("")
	resultStatus.Wrapping = fyne.TextWrapBreak
	resultLog := container.NewGridWrap(fyne.NewSize(360, 140), container.NewVScroll(resultStatus))
	var selectedFiles []string
	pendingFiles := make(map[string]bool)
	filePathStatus := make(map[string]string)
	var refreshFiles func()
	fileList := widget.NewList(
		func() int { return len(selectedFiles) },
		func() fyne.CanvasObject {
			return container.NewBorder(nil, nil, nil, widget.NewButton("移除", nil), widget.NewLabel("文件名"))
		},
		func(index widget.ListItemID, object fyne.CanvasObject) {
			row := object.(*fyne.Container)
			label := row.Objects[0].(*widget.Label)
			remove := row.Objects[1].(*widget.Button)
			path := selectedFiles[index]
			status := filePathStatus[filepath.Clean(path)]
			labelText := path
			if status != "" {
				labelText += "（" + status + "）"
			}
			label.SetText(labelText)
			remove.OnTapped = func() {
				delete(filePathStatus, filepath.Clean(selectedFiles[index]))
				selectedFiles = append(selectedFiles[:index], selectedFiles[index+1:]...)
				refreshFiles()
			}
		},
	)
	refreshFiles = func() {
		fileList.Refresh()
		if len(selectedFiles) == 0 {
			fileStatus.SetText("尚未选择文件")
			return
		}
		fileStatus.SetText(fmt.Sprintf("已选择 %d 个文件", len(selectedFiles)))
	}
	refreshingProject := false
	refreshProject := func() {
		refreshingProject = true
		projectSelect.Options = projectOptions()
		projectSelect.SetSelected("")
		if project := selectedProject(); project != nil {
			projectSelect.SetSelected(projectOptionLabel(*project))
			projectDetails.SetText(fmt.Sprintf("宝塔 API：%s\n雨云存储桶：%s\n凯速目录 ID：%s", valueOr(project.ServerURL, "未配置"), valueOr(project.RainyunBucket, "未配置"), valueOr(project.KstoreFileID, "未配置")))
			serverTarget.SetChecked(project.ServerURL != "")
			rainyunTarget.SetChecked(project.RainyunBucket != "")
			kstoreTarget.SetChecked(project.KstoreFileID != "")
			addHotUpdateFiles(project.LocalFilePaths, &selectedFiles, pendingFiles, filePathStatus, refreshFiles)
		} else {
			projectDetails.SetText("尚未添加项目")
			serverTarget.SetChecked(false)
			rainyunTarget.SetChecked(false)
			kstoreTarget.SetChecked(false)
		}
		projectSelect.Refresh()
		refreshingProject = false
	}
	projectSelect.OnChanged = func(name string) {
		if refreshingProject {
			return
		}
		for _, project := range config.Projects {
			if projectOptionLabel(project) == name {
				config.SelectedProjectID = project.ID
				break
			}
		}
		refreshProject()
		save()
	}

	editProject := func(existing *HotUpdateProject) {
		project := HotUpdateProject{}
		if existing != nil {
			project = *existing
		}
		nameEntry := widget.NewEntry()
		nameEntry.SetText(project.Name)
		remarkEntry := widget.NewEntry()
		remarkEntry.SetPlaceHolder("项目备注，仅用于下拉框显示")
		remarkEntry.SetText(project.Remark)
		serverEntry := widget.NewEntry()
		serverEntry.SetPlaceHolder("http://服务器/项目/path.php")
		serverEntry.SetText(project.ServerURL)
		bucketEntry := widget.NewEntry()
		bucketEntry.SetPlaceHolder("Rainyun 存储桶名称")
		bucketEntry.SetText(project.RainyunBucket)
		kstoreFileIDEntry := widget.NewEntry()
		kstoreFileIDEntry.SetPlaceHolder("凯速目录 ID，例如 3145459")
		kstoreFileIDEntry.SetText(project.KstoreFileID)
		localFilePathsEntry := widget.NewMultiLineEntry()
		localFilePathsEntry.SetPlaceHolder("每行填写一个本地文件路径")
		localFilePathsEntry.SetText(strings.Join(project.LocalFilePaths, "\n"))
		form := dialog.NewForm("项目配置", "保存", "取消", []*widget.FormItem{
			widget.NewFormItem("项目名称", nameEntry),
			widget.NewFormItem("项目备注", remarkEntry),
			widget.NewFormItem("宝塔接收 API", serverEntry),
			widget.NewFormItem("雨云存储桶", bucketEntry),
			widget.NewFormItem("凯速目录 ID", kstoreFileIDEntry),
			widget.NewFormItem("自动加载文件路径", localFilePathsEntry),
		}, func(confirm bool) {
			if !confirm {
				return
			}
			name := strings.TrimSpace(nameEntry.Text)
			if name == "" {
				dialog.ShowError(fmt.Errorf("项目名称不能为空"), parent)
				return
			}
			if strings.TrimSpace(serverEntry.Text) == "" && strings.TrimSpace(bucketEntry.Text) == "" && strings.TrimSpace(kstoreFileIDEntry.Text) == "" {
				dialog.ShowError(fmt.Errorf("至少填写一个上传平台配置"), parent)
				return
			}
			for _, configured := range config.Projects {
				if configured.Name == name && configured.ID != project.ID {
					dialog.ShowError(fmt.Errorf("项目名称已存在"), parent)
					return
				}
			}
			if project.ID == "" {
				project.ID = fmt.Sprintf("%d", time.Now().UnixNano())
				config.Projects = append(config.Projects, project)
			}
			project.Name = name
			project.Remark = strings.TrimSpace(remarkEntry.Text)
			project.ServerURL = strings.TrimSpace(serverEntry.Text)
			project.RainyunBucket = strings.TrimSpace(bucketEntry.Text)
			project.KstoreFileID = strings.TrimSpace(kstoreFileIDEntry.Text)
			project.LocalFilePaths = parseHotUpdateFilePaths(localFilePathsEntry.Text)
			for index := range config.Projects {
				if config.Projects[index].ID == project.ID {
					config.Projects[index] = project
				}
			}
			config.SelectedProjectID = project.ID
			save()
			refreshProject()
		}, parent)
		form.Resize(fyne.NewSize(760, 620))
		form.Show()
	}

	addProject := widget.NewButton("添加项目", func() { editProject(nil) })
	editButton := widget.NewButton("编辑项目", func() {
		if project := selectedProject(); project != nil {
			copy := *project
			editProject(&copy)
		}
	})
	deleteButton := widget.NewButton("删除项目", func() {
		project := selectedProject()
		if project == nil {
			return
		}
		dialog.ShowConfirm("删除项目", "只删除本机保存的项目配置，不会删除服务器或存储桶中的文件。", func(confirm bool) {
			if !confirm {
				return
			}
			projects := make([]HotUpdateProject, 0, len(config.Projects)-1)
			for _, configured := range config.Projects {
				if configured.ID != project.ID {
					projects = append(projects, configured)
				}
			}
			config.Projects = projects
			config.SelectedProjectID = ""
			refreshProject()
			save()
		}, parent)
	})
	credentialsButton := widget.NewButton("密钥管理", func() {
		endpointEntry := widget.NewEntry()
		endpointEntry.SetText(config.RainyunEndpoint)
		accessEntry := widget.NewEntry()
		accessEntry.SetText(config.RainyunAccessKey)
		secretEntry := widget.NewPasswordEntry()
		secretEntry.SetText(config.RainyunSecretKey)
		kstoreUploadEntry := widget.NewEntry()
		kstoreUploadEntry.SetText(config.KstoreUploadEndpoint)
		kstoreAPIEntry := widget.NewEntry()
		kstoreAPIEntry.SetText(config.KstoreAPIEndpoint)
		kstoreTokenEntry := widget.NewPasswordEntry()
		kstoreTokenEntry.SetText(config.KstoreAccessToken)
		form := dialog.NewForm("密钥管理", "保存", "取消", []*widget.FormItem{
			widget.NewFormItem("雨云 API 端点", endpointEntry),
			widget.NewFormItem("雨云 Access Key", accessEntry),
			widget.NewFormItem("雨云 Secret Key", secretEntry),
			widget.NewFormItem("凯速上传节点", kstoreUploadEntry),
			widget.NewFormItem("凯速 API 地址", kstoreAPIEntry),
			widget.NewFormItem("凯速 Access Token", kstoreTokenEntry),
		}, func(confirm bool) {
			if !confirm {
				return
			}
			config.RainyunEndpoint = strings.TrimRight(strings.TrimSpace(endpointEntry.Text), "/")
			config.RainyunAccessKey = strings.TrimSpace(accessEntry.Text)
			config.RainyunSecretKey = strings.TrimSpace(secretEntry.Text)
			config.KstoreUploadEndpoint = strings.TrimRight(strings.TrimSpace(kstoreUploadEntry.Text), "/")
			config.KstoreAPIEndpoint = strings.TrimRight(strings.TrimSpace(kstoreAPIEntry.Text), "/")
			config.KstoreAccessToken = strings.TrimSpace(kstoreTokenEntry.Text)
			save()
			resultStatus.SetText("密钥已保存到本机应用配置")
		}, parent)
		form.Resize(fyne.NewSize(720, 420))
		form.Show()
	})
	var testConnectionsButton *widget.Button
	testConnectionsButton = widget.NewButton("测试连接", func() {
		project := selectedProject()
		if project == nil {
			dialog.ShowInformation("测试连接", "请先选择项目。", parent)
			return
		}
		testServer := serverTarget.Checked
		testRainyun := rainyunTarget.Checked
		testKstore := kstoreTarget.Checked
		if !testServer && !testRainyun && !testKstore {
			dialog.ShowInformation("测试连接", "请先勾选要测试的上传目标。", parent)
			return
		}
		if testServer && project.ServerURL == "" {
			dialog.ShowInformation("测试连接", "当前项目没有配置宝塔 API。", parent)
			return
		}
		if testRainyun && (project.RainyunBucket == "" || config.RainyunAccessKey == "" || config.RainyunSecretKey == "") {
			dialog.ShowInformation("测试连接", "请先配置雨云存储桶和密钥。", parent)
			return
		}
		if testKstore && (project.KstoreFileID == "" || config.KstoreAccessToken == "") {
			dialog.ShowInformation("测试连接", "请先配置凯速目录 ID 和 Access Token。", parent)
			return
		}
		projectCopy := *project
		configCopy := config
		testConnectionsButton.Disable()
		resultStatus.SetText("正在测试所选连接…")
		go func() {
			results := testHotUpdateConnections(projectCopy, configCopy, testServer, testRainyun, testKstore)
			fyne.Do(func() {
				testConnectionsButton.Enable()
				resultStatus.SetText(strings.Join(results, "\n"))
			})
		}()
	})

	addFiles := widget.NewButton("选择多个文件", func() {
		paths, err := openFilesForUpload()
		if err != nil {
			if !errors.Is(err, nativedialog.ErrCancelled) {
				dialog.ShowError(err, parent)
			}
			return
		}
		addHotUpdateFiles(paths, &selectedFiles, pendingFiles, filePathStatus, refreshFiles)
	})
	dropHint := widget.NewLabel("将文件拖到此处，或点击“选择多个文件”")
	dropHint.Alignment = fyne.TextAlignCenter
	clearFiles := widget.NewButton("清空文件", func() {
		selectedFiles = nil
		clear(filePathStatus)
		refreshFiles()
		resultStatus.SetText("")
	})
	var uploadButton *widget.Button
	uploadButton = widget.NewButton("开始上传", nil)
	dropZone := widget.NewCard("拖放文件", "支持一次添加多个文件", container.NewVBox(dropHint, addFiles, clearFiles, uploadButton))
	hotUpdateDropZone = dropZone
	hotUpdateDropHandler = func(uris []fyne.URI) {
		paths := make([]string, 0, len(uris))
		for _, uri := range uris {
			paths = append(paths, uri.Path())
		}
		addHotUpdateFiles(paths, &selectedFiles, pendingFiles, filePathStatus, refreshFiles)
	}
	uploadButton.OnTapped = func() {
		project := selectedProject()
		if project == nil {
			dialog.ShowInformation("热更新", "请先添加或选择项目。", parent)
			return
		}
		if len(selectedFiles) == 0 {
			dialog.ShowInformation("热更新", "请先选择文件。", parent)
			return
		}
		if len(pendingFiles) > 0 {
			dialog.ShowInformation("热更新", "正在检查本地文件路径，请稍候再上传。", parent)
			return
		}
		if !serverTarget.Checked && !rainyunTarget.Checked && !kstoreTarget.Checked {
			dialog.ShowInformation("热更新", "请至少选择一个上传目标。", parent)
			return
		}
		if kstoreTarget.Checked && (project.KstoreFileID == "" || config.KstoreAccessToken == "") {
			dialog.ShowInformation("热更新", "请填写凯速目录 ID 和 Access Token。", parent)
			return
		}
		if rainyunTarget.Checked && (project.RainyunBucket == "" || config.RainyunAccessKey == "" || config.RainyunSecretKey == "") {
			dialog.ShowInformation("热更新", "请填写雨云存储桶和雨云密钥。", parent)
			return
		}
		if serverTarget.Checked && project.ServerURL == "" {
			dialog.ShowInformation("热更新", "当前项目没有配置宝塔 API。", parent)
			return
		}
		files := append([]string(nil), selectedFiles...)
		projectCopy := *project
		configCopy := config
		uploadToServer := serverTarget.Checked
		uploadToRainyun := rainyunTarget.Checked
		uploadToKstore := kstoreTarget.Checked
		uploadButton.Disable()
		resultStatus.SetText("上传中…")
		go func() {
			results := uploadHotUpdateFiles(files, projectCopy, configCopy, uploadToServer, uploadToRainyun, uploadToKstore)
			fyne.Do(func() {
				uploadButton.Enable()
				resultStatus.SetText(strings.Join(results, "\n"))
			})
		}()
	}

	refreshProject()
	projectActions := container.NewHBox(addProject, editButton, deleteButton)
	targets := container.NewVBox(serverTarget, rainyunTarget, kstoreTarget, credentialsButton, testConnectionsButton)
	content := container.NewVBox(
		widget.NewLabel("项目"), projectSelect, projectDetails, projectActions,
		widget.NewLabel("上传目标"), targets,
		container.NewHBox(widget.NewLabel("上传文件"), fileStatus),
		dropZone, container.NewGridWrap(fyne.NewSize(360, 360), fileList), resultLog,
	)
	return container.NewVScroll(content)
}

func addHotUpdateFiles(paths []string, selectedFiles *[]string, pendingFiles map[string]bool, filePathStatus map[string]string, refresh func()) {
	known := make(map[string]bool, len(*selectedFiles))
	for _, path := range *selectedFiles {
		known[filepath.Clean(path)] = true
	}
	candidates := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.Clean(path)
		if path == "." || known[path] || pendingFiles[path] {
			continue
		}
		pendingFiles[path] = true
		filePathStatus[path] = "检查中"
		known[path] = true
		candidates = append(candidates, path)
		*selectedFiles = append(*selectedFiles, path)
	}
	if len(candidates) == 0 {
		return
	}
	refresh()
	go func() {
		statuses := make(map[string]string, len(candidates))
		for _, path := range candidates {
			info, err := os.Stat(path)
			if err != nil {
				statuses[path] = "路径不存在或无法读取"
			} else if !info.Mode().IsRegular() {
				statuses[path] = "不是文件"
			} else {
				statuses[path] = ""
			}
		}
		fyne.Do(func() {
			for _, path := range candidates {
				delete(pendingFiles, path)
				filePathStatus[path] = statuses[path]
			}
			refresh()
		})
	}()
}

func parseHotUpdateFilePaths(value string) []string {
	return normalizeHotUpdateFilePaths(strings.Split(value, "\n"))
}

func normalizeHotUpdateFilePaths(paths []string) []string {
	cleanPaths := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		path = filepath.Clean(strings.TrimSpace(path))
		if path == "" || path == "." || seen[path] {
			continue
		}
		seen[path] = true
		cleanPaths = append(cleanPaths, path)
	}
	return cleanPaths
}

func testHotUpdateConnections(project HotUpdateProject, config HotUpdateConfig, testServer, testRainyun, testKstore bool) []string {
	results := make([]string, 0, 3)
	if testServer {
		started := time.Now()
		err := testServerEndpoint(project.ServerURL)
		if err != nil {
			results = append(results, fmt.Sprintf("宝塔连接失败（%.2f 秒）：%v", time.Since(started).Seconds(), err))
		} else {
			results = append(results, fmt.Sprintf("宝塔连接成功（%.2f 秒）", time.Since(started).Seconds()))
		}
	}
	if testRainyun {
		started := time.Now()
		err := testRainyunBucket(project.RainyunBucket, config)
		if err != nil {
			results = append(results, fmt.Sprintf("雨云连接失败（%.2f 秒）：%v", time.Since(started).Seconds(), err))
		} else {
			results = append(results, fmt.Sprintf("雨云连接成功（%.2f 秒）", time.Since(started).Seconds()))
		}
	}
	if testKstore {
		started := time.Now()
		err := testKstoreDirectory(project.KstoreFileID, config)
		if err != nil {
			results = append(results, fmt.Sprintf("凯速连接失败（%.2f 秒）：%v", time.Since(started).Seconds(), err))
		} else {
			results = append(results, fmt.Sprintf("凯速连接成功（%.2f 秒）", time.Since(started).Seconds()))
		}
	}
	return results
}

func testKstoreDirectory(fileID string, config HotUpdateConfig) error {
	endpoint := fmt.Sprintf("%s/api/v1/file/list/%s?access_token=%s", strings.TrimRight(config.KstoreAPIEndpoint, "/"), url.PathEscape(fileID), url.QueryEscape(config.KstoreAccessToken))
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d：%s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	var result struct {
		Status *int   `json:"status"`
		Msg    string `json:"msg"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("无法解析凯速目录响应：%s", strings.TrimSpace(string(body)))
	}
	if result.Status == nil {
		return fmt.Errorf("凯速目录响应中缺少 status 字段")
	}
	if *result.Status != http.StatusOK {
		return fmt.Errorf("API status %d：%s", *result.Status, result.Msg)
	}
	return nil
}

func testServerEndpoint(endpoint string) error {
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusMethodNotAllowed {
		// path.php accepts POST uploads, so 405 on GET confirms the API is reachable.
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("HTTP %d：%s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func uploadHotUpdateFiles(paths []string, project HotUpdateProject, config HotUpdateConfig, uploadToServer, uploadToRainyun, uploadToKstore bool) []string {
	results := make([]string, 0, len(paths)*2)
	var rainyunStarted time.Time
	if uploadToRainyun {
		rainyunStarted = time.Now()
	}
	for _, path := range paths {
		if uploadToRainyun {
			if err := uploadFileToRainyun(path, project.RainyunBucket, project.Name, config); err != nil {
				results = append(results, fmt.Sprintf("雨云 失败 %s：%v", filepath.Base(path), err))
			} else {
				results = append(results, fmt.Sprintf("雨云 成功 %s", filepath.Base(path)))
			}
		}
	}
	if uploadToRainyun {
		results = append(results, fmt.Sprintf("雨云耗时：%.2f 秒", time.Since(rainyunStarted).Seconds()))
	}
	if uploadToServer {
		serverStarted := time.Now()
		serverResults, err := uploadFilesToServer(paths, project.ServerURL)
		if err != nil {
			for _, path := range paths {
				results = append(results, fmt.Sprintf("宝塔 失败 %s：%v", filepath.Base(path), err))
			}
		} else {
			results = append(results, serverResults...)
		}
		results = append(results, fmt.Sprintf("宝塔耗时：%.2f 秒", time.Since(serverStarted).Seconds()))
	}
	if uploadToKstore {
		started := time.Now()
		for _, path := range paths {
			if err := uploadFileToKstore(path, project.KstoreFileID, config); err != nil {
				results = append(results, fmt.Sprintf("凯速 失败 %s：%v", filepath.Base(path), err))
			} else {
				results = append(results, fmt.Sprintf("凯速 成功 %s", filepath.Base(path)))
			}
		}
		results = append(results, fmt.Sprintf("凯速耗时：%.2f 秒", time.Since(started).Seconds()))
	}
	return results
}

func uploadFilesToServer(paths []string, endpoint string) ([]string, error) {
	if len(paths) == 1 {
		if _, err := postFilesToServer(paths, endpoint, false); err != nil {
			return nil, err
		}
		return []string{fmt.Sprintf("宝塔 成功 %s", filepath.Base(paths[0]))}, nil
	}
	body, err := postFilesToServer(paths, endpoint, true)
	if err == nil {
		var response struct {
			Files []struct {
				Name    string `json:"name"`
				Success bool   `json:"success"`
				Message string `json:"message"`
			} `json:"files"`
		}
		if json.Unmarshal([]byte(body), &response) == nil && len(response.Files) == len(paths) {
			results := make([]string, 0, len(paths))
			for index, item := range response.Files {
				if item.Success {
					results = append(results, fmt.Sprintf("宝塔 成功 %s", filepath.Base(paths[index])))
				} else {
					results = append(results, fmt.Sprintf("宝塔 失败 %s：%s", filepath.Base(paths[index]), item.Message))
				}
			}
			return results, nil
		}
		results := make([]string, 0, len(paths))
		for _, path := range paths {
			results = append(results, fmt.Sprintf("宝塔 成功 %s", filepath.Base(path)))
		}
		return results, nil
	}
	if !errors.Is(err, errBatchUploadUnsupported) {
		return nil, err
	}
	results := make([]string, 0, len(paths))
	for _, path := range paths {
		if _, uploadErr := postFilesToServer([]string{path}, endpoint, false); uploadErr != nil {
			results = append(results, fmt.Sprintf("宝塔 失败 %s：%v", filepath.Base(path), uploadErr))
		} else {
			results = append(results, fmt.Sprintf("宝塔 成功 %s", filepath.Base(path)))
		}
	}
	return results, nil
}

var errBatchUploadUnsupported = errors.New("server does not support batch upload")

func postFilesToServer(paths []string, endpoint string, batch bool) (string, error) {
	requestBody, err := os.CreateTemp("", "autogo-hot-update-*.multipart")
	if err != nil {
		return "", err
	}
	defer os.Remove(requestBody.Name())
	multipartWriter := multipart.NewWriter(requestBody)
	fieldName := "file"
	if batch {
		fieldName = "files[]"
	}
	for _, path := range paths {
		file, openErr := os.Open(path)
		if openErr != nil {
			requestBody.Close()
			return "", openErr
		}
		part, createErr := multipartWriter.CreateFormFile(fieldName, filepath.Base(path))
		if createErr == nil {
			_, createErr = io.Copy(part, file)
		}
		file.Close()
		if createErr != nil {
			requestBody.Close()
			return "", createErr
		}
	}
	if err = multipartWriter.Close(); err != nil {
		requestBody.Close()
		return "", err
	}
	if _, err = requestBody.Seek(0, io.SeekStart); err != nil {
		requestBody.Close()
		return "", err
	}
	bodyInfo, err := requestBody.Stat()
	if err != nil {
		requestBody.Close()
		return "", err
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, requestBody)
	if err != nil {
		requestBody.Close()
		return "", err
	}
	request.ContentLength = bodyInfo.Size()
	request.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	client := &http.Client{Timeout: 3 * time.Minute}
	response, err := client.Do(request)
	requestBody.Close()
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
	if batch && response.StatusCode == http.StatusMethodNotAllowed {
		return "", errBatchUploadUnsupported
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d：%s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	return string(body), nil
}

func uploadFileToRainyun(path, bucket, projectName string, config HotUpdateConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	client, err := newRainyunClient(config)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	projectFolder := pathpkg.Base(strings.TrimRight(strings.ReplaceAll(projectName, "\\", "/"), "/"))
	if projectFolder == "." || projectFolder == ".." || projectFolder == "/" {
		return fmt.Errorf("项目名称不能用作雨云文件夹名称")
	}
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(pathpkg.Join(projectFolder, filepath.Base(path))),
		Body:   file,
	})
	return err
}

func uploadFileToKstore(path, fileID string, config HotUpdateConfig) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	fileInfo, err := file.Stat()
	if err != nil {
		return err
	}
	if fileInfo.Size() > 1<<30 {
		return fmt.Errorf("凯速单文件限制为 1.0 GB")
	}
	requestURL := fmt.Sprintf("%s/upload/%s?access_token=%s", strings.TrimRight(config.KstoreUploadEndpoint, "/"), url.PathEscape(fileID), url.QueryEscape(config.KstoreAccessToken))
	requestBody, err := os.CreateTemp("", "autogo-kstore-*.multipart")
	if err != nil {
		return err
	}
	defer func() {
		requestBody.Close()
		os.Remove(requestBody.Name())
	}()
	writer := multipart.NewWriter(requestBody)
	part, err := writer.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return err
	}
	if _, err = io.Copy(part, file); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	bodyInfo, err := requestBody.Stat()
	if err != nil {
		return err
	}
	if _, err = requestBody.Seek(0, io.SeekStart); err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, requestURL, requestBody)
	if err != nil {
		return err
	}
	request.ContentLength = bodyInfo.Size()
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := (&http.Client{Timeout: 5 * time.Minute}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d：%s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var result struct {
		Code *int   `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return fmt.Errorf("无法解析凯速响应：%s", strings.TrimSpace(string(responseBody)))
	} else if result.Code == nil {
		return fmt.Errorf("凯速响应中缺少 code 字段：%s", strings.TrimSpace(string(responseBody)))
	} else if *result.Code != 0 {
		return fmt.Errorf("API code %d：%s", *result.Code, result.Msg)
	}
	return nil
}

func testRainyunBucket(bucket string, config HotUpdateConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := newRainyunClient(config)
	if err != nil {
		return err
	}
	_, err = client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)})
	return err
}

func newRainyunClient(config HotUpdateConfig) (*s3.Client, error) {
	endpoint, err := url.Parse(config.RainyunEndpoint)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, fmt.Errorf("雨云 API 端点无效")
	}
	awsConfig := aws.Config{
		Region:      "cn-nb1",
		Credentials: credentials.NewStaticCredentialsProvider(config.RainyunAccessKey, config.RainyunSecretKey, ""),
	}
	return s3.NewFromConfig(awsConfig, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(strings.TrimRight(config.RainyunEndpoint, "/"))
		options.UsePathStyle = true
	}), nil
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
