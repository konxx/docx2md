//go:build windows

package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"docbridge/internal/converter"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

const appName = "DocBridge"

type appConfig struct {
	OutputDir    string `json:"outputDir"`
	PandocPath   string `json:"pandocPath"`
	ReferenceDoc string `json:"referenceDoc"`
	Recursive    bool   `json:"recursive"`
	Overwrite    bool   `json:"overwrite"`
}

type historyItem struct {
	Time      string
	Status    string
	Direction string
	Source    string
	Output    string
}

type historyModel struct {
	walk.TableModelBase
	walk.SorterBase
	items []*historyItem
}

func newHistoryModel() *historyModel {
	return &historyModel{
		items: make([]*historyItem, 0, 32),
	}
}

func (m *historyModel) RowCount() int {
	return len(m.items)
}

func (m *historyModel) Value(row, col int) interface{} {
	item := m.items[row]
	switch col {
	case 0:
		return item.Time
	case 1:
		return item.Status
	case 2:
		return item.Direction
	case 3:
		return item.Source
	case 4:
		return item.Output
	default:
		return ""
	}
}

func (m *historyModel) Sort(col int, order walk.SortOrder) error {
	lessFn := func(i, j int) bool {
		a := m.items[i]
		b := m.items[j]

		var cmp int
		switch col {
		case 0:
			cmp = strings.Compare(a.Time, b.Time)
		case 1:
			cmp = strings.Compare(a.Status, b.Status)
		case 2:
			cmp = strings.Compare(a.Direction, b.Direction)
		case 3:
			cmp = strings.Compare(a.Source, b.Source)
		case 4:
			cmp = strings.Compare(a.Output, b.Output)
		default:
			cmp = 0
		}

		if order == walk.SortAscending {
			return cmp < 0
		}
		return cmp > 0
	}

	sort.SliceStable(m.items, lessFn)
	m.SorterBase.Sort(col, order)
	m.PublishRowsReset()
	return nil
}

func (m *historyModel) Add(item *historyItem) {
	m.items = append([]*historyItem{item}, m.items...)
	m.PublishRowsReset()
}

type dashboard struct {
	mainWindow *walk.MainWindow

	sourceEdit    *walk.LineEdit
	outputEdit    *walk.LineEdit
	pandocEdit    *walk.LineEdit
	referenceEdit *walk.LineEdit

	recursiveCheck *walk.CheckBox
	overwriteCheck *walk.CheckBox

	progressBar   *walk.ProgressBar
	statusLabel   *walk.Label
	progressLabel *walk.Label
	summaryLabel  *walk.Label
	logView       *walk.TextEdit
	historyView   *walk.TableView
	startButton   *walk.PushButton

	service      *converter.Service
	historyModel *historyModel
	config       appConfig
	configPath   string

	logs []string

	mu      sync.Mutex
	running bool
}

func Run() {
	d := newDashboard()
	if err := d.run(); err != nil {
		walk.MsgBox(nil, appName, "启动失败:\n"+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func newDashboard() *dashboard {
	d := &dashboard{
		service:      converter.NewService(),
		historyModel: newHistoryModel(),
		logs:         make([]string, 0, 256),
		configPath:   resolveConfigPath(),
		config: appConfig{
			Recursive: true,
			Overwrite: false,
		},
	}
	d.loadConfig()
	return d
}

func (d *dashboard) run() error {
	window := MainWindow{
		AssignTo: &d.mainWindow,
		Title:    appName,
		MinSize:  Size{Width: 1120, Height: 760},
		Size:     Size{Width: 1220, Height: 840},
		Layout:   VBox{Margins: Margins{Left: 14, Top: 14, Right: 14, Bottom: 14}, Spacing: 12},
		Children: []Widget{
			Composite{
				Layout: VBox{MarginsZero: true, Spacing: 2},
				Children: []Widget{
					Label{
						Text: "DocBridge",
						Font: Font{Family: "Segoe UI", PointSize: 20, Bold: true},
					},
					Label{
						Text: "轻量 Windows 桌面转换器：DOCX 与 Markdown 双向互转，支持单文件、文件夹批量与自动格式识别。",
					},
				},
			},
			GroupBox{
				Title:  "来源与输出",
				Layout: Grid{Columns: 4},
				Children: []Widget{
					Label{Text: "来源路径"},
					LineEdit{AssignTo: &d.sourceEdit},
					PushButton{Text: "选择文件", OnClicked: d.pickSourceFile},
					PushButton{Text: "选择文件夹", OnClicked: d.pickSourceFolder},

					Label{Text: "输出目录"},
					LineEdit{AssignTo: &d.outputEdit, Text: d.config.OutputDir},
					PushButton{Text: "选择目录", OnClicked: d.pickOutputFolder},
					PushButton{Text: "打开目录", OnClicked: d.openOutputDir},

					CheckBox{AssignTo: &d.recursiveCheck, Text: "递归扫描子文件夹", Checked: d.config.Recursive, ColumnSpan: 2},
					CheckBox{AssignTo: &d.overwriteCheck, Text: "允许覆盖已存在输出", Checked: d.config.Overwrite, ColumnSpan: 2},
				},
			},
			GroupBox{
				Title:  "转换引擎与样式",
				Layout: Grid{Columns: 4},
				Children: []Widget{
					Label{Text: "Pandoc 路径"},
					LineEdit{AssignTo: &d.pandocEdit, Text: d.config.PandocPath},
					PushButton{Text: "选择程序", OnClicked: d.pickPandocBinary},
					PushButton{Text: "自动探测", OnClicked: d.detectPandoc},

					Label{Text: "参考样式 DOCX"},
					LineEdit{AssignTo: &d.referenceEdit, Text: d.config.ReferenceDoc},
					PushButton{Text: "选择样式", OnClicked: d.pickReferenceDoc},
					PushButton{Text: "清空", OnClicked: d.clearReferenceDoc},

					Label{
						ColumnSpan: 4,
						Text:       "说明：DOCX -> Markdown 时会抽取图片到同名 _media 文件夹；Markdown -> DOCX 时可指定参考样式文档，以便尽量保留字体、段落和页边距风格。",
					},
				},
			},
			GroupBox{
				Title:  "执行状态",
				Layout: VBox{MarginsZero: false, Spacing: 8},
				Children: []Widget{
					Label{AssignTo: &d.statusLabel, Text: "就绪", Font: Font{Family: "Segoe UI", PointSize: 12, Bold: true}},
					ProgressBar{AssignTo: &d.progressBar, MinValue: 0, MaxValue: 100},
					Label{AssignTo: &d.progressLabel, Text: "等待开始"},
					Label{AssignTo: &d.summaryLabel, Text: "支持自动识别 DOCX / Markdown，单文件与整文件夹都可直接处理。"},
					Composite{
						Layout: HBox{},
						Children: []Widget{
							HSpacer{},
							PushButton{
								AssignTo:  &d.startButton,
								Text:      "开始转换",
								OnClicked: d.startConversion,
							},
						},
					},
				},
			},
			HSplitter{
				Children: []Widget{
					GroupBox{
						Title:  "最近任务",
						Layout: VBox{},
						Children: []Widget{
							TableView{
								AssignTo:        &d.historyView,
								Model:           d.historyModel,
								AlternatingRowBG: true,
								LastColumnStretched: true,
								Columns: []TableViewColumn{
									{Title: "时间", Width: 110},
									{Title: "状态", Width: 80},
									{Title: "方向", Width: 120},
									{Title: "来源", Width: 220},
									{Title: "输出", Width: 320},
								},
							},
						},
					},
					GroupBox{
						Title:  "运行日志",
						Layout: VBox{},
						Children: []Widget{
							TextEdit{
								AssignTo: &d.logView,
								ReadOnly: true,
								VScroll:  true,
							},
						},
					},
				},
			},
		},
	}

	_, err := window.Run()
	return err
}

func (d *dashboard) startConversion() {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return
	}
	d.running = true
	d.mu.Unlock()

	config := d.collectConfig()
	if err := d.saveConfig(config); err != nil {
		d.showError(err)
		d.finishRunState(false)
		return
	}

	jobs, err := d.service.Plan(config)
	if err != nil {
		d.showError(err)
		d.finishRunState(false)
		return
	}

	if strings.TrimSpace(config.PandocPath) == "" {
		resolved, err := d.service.ResolvePandocPath("")
		if err != nil {
			d.showError(err)
			d.finishRunState(false)
			return
		}
		config.PandocPath = resolved
		d.pandocEdit.SetText(resolved)
	}

	d.setRunning(true, "准备执行转换")
	d.setProgress(0, "正在创建任务队列")
	d.setSummary(fmt.Sprintf("共发现 %d 个待处理文件。", len(jobs)))
	d.addLog(fmt.Sprintf("开始处理 %d 个任务。", len(jobs)))

	go func() {
		ctx := context.Background()
		successCount := 0

		for index, job := range jobs {
			current := index + 1
			d.setProgress(percent(current-1, len(jobs)), fmt.Sprintf("处理中 %d/%d：%s", current, len(jobs), filepath.Base(job.SourcePath)))
			d.addLog(fmt.Sprintf("转换：%s -> %s", job.SourcePath, job.OutputPath))

			result := d.service.Convert(ctx, job, config)
			d.addHistory(result)

			if result.Err != nil {
				d.addLog(fmt.Sprintf("失败：%v", result.Err))
				if result.Detail != "" {
					d.addLog(result.Detail)
				}
				continue
			}

			successCount++
			d.addLog(fmt.Sprintf("完成：%s", result.Output))
		}

		d.setProgress(100, "全部任务已结束")
		d.setStatus(fmt.Sprintf("完成 %d/%d", successCount, len(jobs)))
		d.setSummary(fmt.Sprintf("成功 %d 个，失败 %d 个。", successCount, len(jobs)-successCount))
		d.finishRunState(true)
	}()
}

func (d *dashboard) collectConfig() converter.Config {
	return converter.Config{
		SourcePath:   strings.TrimSpace(d.sourceEdit.Text()),
		OutputDir:    strings.TrimSpace(d.outputEdit.Text()),
		PandocPath:   strings.TrimSpace(d.pandocEdit.Text()),
		ReferenceDoc: strings.TrimSpace(d.referenceEdit.Text()),
		Recursive:    d.recursiveCheck.Checked(),
		Overwrite:    d.overwriteCheck.Checked(),
	}
}

func (d *dashboard) finishRunState(succeeded bool) {
	d.mu.Lock()
	d.running = false
	d.mu.Unlock()

	d.mainWindow.Synchronize(func() {
		d.startButton.SetEnabled(true)
		if !succeeded {
			d.statusLabel.SetText("失败")
		}
	})
}

func (d *dashboard) setRunning(running bool, status string) {
	d.mainWindow.Synchronize(func() {
		d.startButton.SetEnabled(!running)
		d.statusLabel.SetText(status)
	})
}

func (d *dashboard) setStatus(text string) {
	d.mainWindow.Synchronize(func() {
		d.statusLabel.SetText(text)
	})
}

func (d *dashboard) setProgress(value int, text string) {
	d.mainWindow.Synchronize(func() {
		d.progressBar.SetValue(value)
		d.progressLabel.SetText(text)
	})
}

func (d *dashboard) setSummary(text string) {
	d.mainWindow.Synchronize(func() {
		d.summaryLabel.SetText(text)
	})
}

func (d *dashboard) addLog(message string) {
	d.mu.Lock()
	updated := append(d.logs, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), message))
	d.logs = updated
	logText := strings.Join(updated, "\r\n")
	d.mu.Unlock()

	d.mainWindow.Synchronize(func() {
		d.logView.SetText(logText)
	})
}

func (d *dashboard) addHistory(result converter.Result) {
	item := &historyItem{
		Time:      result.FinishedAt.Format("15:04:05"),
		Status:    "成功",
		Direction: string(result.Job.Direction),
		Source:    result.Job.SourcePath,
		Output:    result.Output,
	}
	if result.Err != nil {
		item.Status = "失败"
	}

	d.mainWindow.Synchronize(func() {
		d.historyModel.Add(item)
	})
}

func (d *dashboard) pickSourceFile() {
	dialog := walk.FileDialog{
		Title:  "选择 DOCX 或 Markdown 文件",
		Filter: "可转换文件 (*.docx;*.md;*.markdown)|*.docx;*.md;*.markdown",
	}
	accepted, err := dialog.ShowOpen(d.mainWindow)
	if err != nil {
		d.showError(err)
		return
	}
	if !accepted {
		return
	}

	d.sourceEdit.SetText(dialog.FilePath)
	if strings.TrimSpace(d.outputEdit.Text()) == "" {
		d.outputEdit.SetText(filepath.Dir(dialog.FilePath))
	}
}

func (d *dashboard) pickSourceFolder() {
	dialog := walk.FileDialog{Title: "选择文件夹"}
	accepted, err := dialog.ShowBrowseFolder(d.mainWindow)
	if err != nil {
		d.showError(err)
		return
	}
	if !accepted {
		return
	}

	d.sourceEdit.SetText(dialog.FilePath)
	if strings.TrimSpace(d.outputEdit.Text()) == "" {
		d.outputEdit.SetText(filepath.Join(dialog.FilePath, "converted"))
	}
}

func (d *dashboard) pickOutputFolder() {
	dialog := walk.FileDialog{Title: "选择输出目录"}
	accepted, err := dialog.ShowBrowseFolder(d.mainWindow)
	if err != nil {
		d.showError(err)
		return
	}
	if !accepted {
		return
	}
	d.outputEdit.SetText(dialog.FilePath)
}

func (d *dashboard) pickPandocBinary() {
	dialog := walk.FileDialog{
		Title:  "选择 pandoc.exe",
		Filter: "可执行程序 (*.exe)|*.exe",
	}
	accepted, err := dialog.ShowOpen(d.mainWindow)
	if err != nil {
		d.showError(err)
		return
	}
	if !accepted {
		return
	}
	d.pandocEdit.SetText(dialog.FilePath)
}

func (d *dashboard) pickReferenceDoc() {
	dialog := walk.FileDialog{
		Title:  "选择参考样式 DOCX",
		Filter: "Word 文档 (*.docx)|*.docx",
	}
	accepted, err := dialog.ShowOpen(d.mainWindow)
	if err != nil {
		d.showError(err)
		return
	}
	if !accepted {
		return
	}
	d.referenceEdit.SetText(dialog.FilePath)
}

func (d *dashboard) clearReferenceDoc() {
	d.referenceEdit.SetText("")
}

func (d *dashboard) detectPandoc() {
	path, err := d.service.ResolvePandocPath(strings.TrimSpace(d.pandocEdit.Text()))
	if err != nil {
		d.showError(err)
		return
	}
	d.pandocEdit.SetText(path)
	d.addLog("已定位 pandoc: " + path)
}

func (d *dashboard) openOutputDir() {
	target := strings.TrimSpace(d.outputEdit.Text())
	if target == "" {
		walk.MsgBox(d.mainWindow, appName, "请先指定输出目录。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}

	if err := exec.Command("explorer.exe", target).Start(); err != nil {
		d.showError(err)
	}
}

func (d *dashboard) showError(err error) {
	if err == nil {
		return
	}
	walk.MsgBox(d.mainWindow, appName, err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	d.addLog("错误：" + err.Error())
}

func (d *dashboard) loadConfig() {
	content, err := os.ReadFile(d.configPath)
	if err != nil {
		return
	}

	var cfg appConfig
	if err := json.Unmarshal(content, &cfg); err != nil {
		return
	}

	d.config = cfg
	if !cfg.Recursive {
		d.config.Recursive = false
	}
}

func (d *dashboard) saveConfig(converterConfig converter.Config) error {
	cfg := appConfig{
		OutputDir:    converterConfig.OutputDir,
		PandocPath:   converterConfig.PandocPath,
		ReferenceDoc: converterConfig.ReferenceDoc,
		Recursive:    converterConfig.Recursive,
		Overwrite:    converterConfig.Overwrite,
	}

	if err := os.MkdirAll(filepath.Dir(d.configPath), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	content, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	if err := os.WriteFile(d.configPath, content, 0o644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	d.config = cfg
	return nil
}

func resolveConfigPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".", "docbridge.config.json")
	}
	return filepath.Join(configDir, "DocBridge", "config.json")
}

func percent(done, total int) int {
	if total <= 0 {
		return 0
	}
	value := int(float64(done) / float64(total) * 100)
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}
