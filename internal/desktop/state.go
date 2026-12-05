package desktop

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
)

// BatchProgress 描述批量转换实时状态快照。
type BatchProgress struct {
	Running   bool
	Done      int
	Total     int
	Succeeded int
	Skipped   int
	Failed    int
	OutputDir string
	Items     []BatchItemResult
	LastError string
	Duration  int64
}

// Workspace 管理整个 Native UI 桌面工作台的可变状态与异步后台任务。
type Workspace struct {
	Service *Service
	mu      sync.Mutex

	onChange func()

	// 配置与书籍元信息
	Cfg            Config
	Book           *LoadedBook
	Title          string
	Author         string
	OutputPath     string
	Cover          *CoverInfo
	Chapters       []ChapterItem
	SelectedChapID int
	Preview        *ChapterPreview
	PreviewRawMode bool // false=排版预览, true=原始行号

	// 页面路由 ("overview" | "chapters" | "style" | "batch" | "settings")
	ActivePage string

	// 章节筛选与编辑态
	ChapterSearch      string
	ShortChapThreshold int
	OnlyShortChapters  bool
	EditingChapID      int
	EditingChapTitle   string

	// 异步任务状态
	Busy            bool
	BusyMessage     string
	LastConvert     *ConvertResponse
	StatusMessage   string
	StatusIsError   bool
	ToastMessage    string
	ToastIsError    bool
	ToastSeq        int

	// 弹窗状态：插入章节 / 分章规则
	ShowInsertDialog    bool
	InsertLineText      string
	InsertTitle         string
	ShowSplitRuleDialog bool

	// 批量转换页面状态
	BatchInputDir   string
	BatchOutputDir  string
	BatchAuthor     string
	BatchSkipExist  bool
	BatchJobs       int
	BatchEnableMobi bool
	Batch           BatchProgress
	batchCancel     context.CancelFunc
	convertCancel   context.CancelFunc

	// 附加正则输入缓冲（每行一条）
	AdditionalRegText string
}

// NewWorkspace 初始化工作台并加载默认配置。
func NewWorkspace(svc *Service, onChange func()) *Workspace {
	cfg := svc.LoadConfig()
	w := &Workspace{
		Service:            svc,
		onChange:           onChange,
		Cfg:                cfg,
		ActivePage:         "overview",
		ShortChapThreshold: 500,
		BatchSkipExist:     true,
		BatchJobs:          runtime.NumCPU(),
		AdditionalRegText:  strings.Join(cfg.Split.AdditionalReg, "\n"),
		StatusMessage:      "就绪：拖入或点击导入 TXT 文件开始转换",
	}
	return w
}

// Lock / Unlock 供 UI 渲染和回调读取一致快照。
func (w *Workspace) Lock()   { w.mu.Lock() }
func (w *Workspace) Unlock() { w.mu.Unlock() }

func (w *Workspace) notify() {
	if w.onChange != nil {
		w.onChange()
	}
}

// SetToast 设置提示条信息（调用方需已持有或未持有锁？统一内部加锁版本）。
func (w *Workspace) SetToast(msg string, isErr bool) {
	w.mu.Lock()
	w.ToastMessage = msg
	w.ToastIsError = isErr
	w.ToastSeq++
	w.StatusMessage = msg
	w.StatusIsError = isErr
	w.mu.Unlock()
	w.notify()
}

// Close 取消进行中的后台转换任务，保证优雅退出。
func (w *Workspace) Close() {
	w.mu.Lock()
	if w.batchCancel != nil {
		w.batchCancel()
		w.batchCancel = nil
	}
	if w.convertCancel != nil {
		w.convertCancel()
		w.convertCancel = nil
	}
	w.mu.Unlock()
}

// ImportPath 智能导入路径：目录进入批量模式，文件加载并自动识别章节。
func (w *Workspace) ImportPath(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		w.SetToast(fmt.Sprintf("无法访问路径: %v", err), true)
		return
	}
	if info.IsDir() {
		w.mu.Lock()
		w.BatchInputDir = path
		if w.BatchOutputDir == "" {
			w.BatchOutputDir = path
		}
		w.ActivePage = "batch"
		w.StatusMessage = "已载入批量目录: " + path
		w.StatusIsError = false
		w.mu.Unlock()
		w.notify()
		return
	}
	w.LoadBookAsync(path)
}

// LoadBookAsync 异步加载 TXT 并自动分章。
func (w *Workspace) LoadBookAsync(path string) {
	w.mu.Lock()
	if w.Busy {
		w.mu.Unlock()
		return
	}
	w.Busy = true
	w.BusyMessage = "正在解析文本与识别章节..."
	splitCfg := w.Cfg.Split
	w.mu.Unlock()
	w.notify()

	go func() {
		book, err := w.Service.LoadTxtFile(path)
		if err != nil {
			w.mu.Lock()
			w.Busy = false
			w.BusyMessage = ""
			w.StatusMessage = err.Error()
			w.StatusIsError = true
			w.ToastMessage = err.Error()
			w.ToastIsError = true
			w.ToastSeq++
			w.mu.Unlock()
			w.notify()
			return
		}
		chapters, derr := w.Service.DetectChapters(splitCfg)
		var preview *ChapterPreview
		selectedID := 0
		if derr == nil && len(chapters) > 0 {
			selectedID = chapters[0].ID
			preview, _ = w.Service.GetChapterPreview(chapters[0], splitCfg)
		}

		w.mu.Lock()
		w.Busy = false
		w.BusyMessage = ""
		w.Book = book
		w.Title = book.InferredTitle
		w.OutputPath = ""
		w.LastConvert = nil
		if w.ActivePage == "batch" || w.ActivePage == "settings" {
			w.ActivePage = "overview"
		}
		if derr != nil {
			w.Chapters = nil
			w.SelectedChapID = 0
			w.Preview = nil
			w.StatusMessage = fmt.Sprintf("已加载 %s，但分章失败: %v", book.FileName, derr)
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else {
			w.Chapters = chapters
			w.SelectedChapID = selectedID
			w.Preview = preview
			w.StatusMessage = fmt.Sprintf("已加载 %s（%s，共 %d 章）", book.FileName, book.Encoding, len(chapters))
			w.StatusIsError = false
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = false
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	}()
}

// RedetectChaptersAsync 按当前分章参数重新识别章节。
func (w *Workspace) RedetectChaptersAsync() {
	w.mu.Lock()
	if w.Book == nil || w.Busy {
		w.mu.Unlock()
		return
	}
	w.Cfg.Split.AdditionalReg = parseLines(w.AdditionalRegText)
	splitCfg := w.Cfg.Split
	w.Busy = true
	w.BusyMessage = "正在重新识别章节..."
	w.mu.Unlock()
	w.notify()

	go func() {
		chapters, err := w.Service.DetectChapters(splitCfg)
		var preview *ChapterPreview
		selectedID := 0
		if err == nil && len(chapters) > 0 {
			selectedID = chapters[0].ID
			preview, _ = w.Service.GetChapterPreview(chapters[0], splitCfg)
		}
		w.mu.Lock()
		w.Busy = false
		w.BusyMessage = ""
		if err != nil {
			w.StatusMessage = "重新识别失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else {
			w.Chapters = chapters
			w.SelectedChapID = selectedID
			w.Preview = preview
			w.EditingChapID = 0
			w.StatusMessage = fmt.Sprintf("重新识别完成，共 %d 章", len(chapters))
			w.StatusIsError = false
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = false
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	}()
}

// SelectChapter 选中章节并刷新预览（调用方未持锁）。
func (w *Workspace) SelectChapter(chapID int) {
	w.mu.Lock()
	var target *ChapterItem
	for i := range w.Chapters {
		if w.Chapters[i].ID == chapID {
			cp := w.Chapters[i]
			target = &cp
			break
		}
	}
	if target == nil {
		w.mu.Unlock()
		return
	}
	w.SelectedChapID = chapID
	splitCfg := w.Cfg.Split
	w.mu.Unlock()

	preview, err := w.Service.GetChapterPreview(*target, splitCfg)
	w.mu.Lock()
	if w.SelectedChapID == chapID {
		if err == nil {
			w.Preview = preview
		} else {
			w.StatusMessage = "预览加载失败: " + err.Error()
			w.StatusIsError = true
		}
	}
	w.mu.Unlock()
	w.notify()
}
