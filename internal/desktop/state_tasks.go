package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// StartConvertAsync 异步执行当前单本转换。
func (w *Workspace) StartConvertAsync() {
	w.mu.Lock()
	if w.Book == nil {
		w.mu.Unlock()
		w.SetToast("请先导入 TXT 文件", true)
		return
	}
	if w.Busy {
		w.mu.Unlock()
		return
	}
	w.Cfg.Split.AdditionalReg = parseLines(w.AdditionalRegText)
	coverPath := ""
	if w.Cover != nil {
		coverPath = w.Cover.Path
	}
	chs := make([]ChapterItem, len(w.Chapters))
	copy(chs, w.Chapters)
	req := ConvertRequest{
		Title:          w.Title,
		Author:         w.Author,
		OutputPath:     w.OutputPath,
		CoverImagePath: coverPath,
		Split:          w.Cfg.Split,
		Style:          w.Cfg.Style,
		Advanced:       w.Cfg.Advanced,
		Chapters:       chs,
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.convertCancel = cancel
	w.Busy = true
	w.BusyMessage = "正在生成 EPUB..."
	w.mu.Unlock()
	w.notify()

	go func() {
		defer cancel()
		res, err := w.Service.ConvertCurrent(ctx, req)
		w.mu.Lock()
		w.Busy = false
		w.BusyMessage = ""
		w.convertCancel = nil
		if err != nil {
			w.StatusMessage = "转换失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else {
			w.LastConvert = res
			msg := fmt.Sprintf("转换成功：%s（%d 章，%d ms）", filepath.Base(res.EpubPath), res.ChapterCount, res.DurationMs)
			if res.MobiPath != "" {
				msg += " + MOBI"
			}
			w.StatusMessage = msg
			w.StatusIsError = false
			w.ToastMessage = msg
			w.ToastIsError = false
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	}()
}

// StartBatchAsync 异步执行批量目录转换，逐文件实时更新进度。
func (w *Workspace) StartBatchAsync() {
	w.mu.Lock()
	if w.Batch.Running {
		w.mu.Unlock()
		return
	}
	if strings.TrimSpace(w.BatchInputDir) == "" {
		w.mu.Unlock()
		w.SetToast("请先选择批量输入目录", true)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.batchCancel = cancel
	req := BatchRequest{
		InputDir:     w.BatchInputDir,
		OutputDir:    w.BatchOutputDir,
		Author:       w.BatchAuthor,
		SkipExisting: w.BatchSkipExist,
		Jobs:         w.BatchJobs,
		EnableMobi:   w.BatchEnableMobi,
		FontIndex:    w.Cfg.Style.FontIndex,
		ConfigPath:   w.Cfg.ConfigPath,
		EReadersPath: w.Cfg.EReadersPath,
		Advanced:     w.Cfg.Advanced,
	}
	w.Batch = BatchProgress{
		Running:   true,
		OutputDir: req.OutputDir,
	}
	w.mu.Unlock()
	w.notify()

	go func() {
		defer cancel()
		resp, err := w.Service.RunBatchConvert(ctx, req, func(done, total int, item BatchItemResult) {
			w.mu.Lock()
			w.Batch.Done = done
			w.Batch.Total = total
			w.Batch.Items = append(w.Batch.Items, item)
			switch item.Status {
			case "ok":
				w.Batch.Succeeded++
			case "skipped":
				w.Batch.Skipped++
			default:
				w.Batch.Failed++
			}
			w.mu.Unlock()
			w.notify()
		})
		w.mu.Lock()
		w.Batch.Running = false
		w.batchCancel = nil
		if err != nil {
			w.Batch.LastError = err.Error()
			w.StatusMessage = "批量转换失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else if resp != nil {
			w.Batch.OutputDir = resp.OutputDir
			w.Batch.Total = resp.Total
			w.Batch.Done = resp.Total
			w.Batch.Succeeded = resp.Succeeded
			w.Batch.Skipped = resp.Skipped
			w.Batch.Failed = resp.Failed
			w.Batch.Items = resp.Items
			w.Batch.Duration = resp.DurationMs
			msg := fmt.Sprintf("批量完成：成功 %d / 跳过 %d / 失败 %d（共 %d 本，%d ms）",
				resp.Succeeded, resp.Skipped, resp.Failed, resp.Total, resp.DurationMs)
			w.StatusMessage = msg
			w.StatusIsError = resp.Failed > 0
			w.ToastMessage = msg
			w.ToastIsError = resp.Failed > 0
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	}()
}

// CancelBatch 取消正在进行的批量转换。
func (w *Workspace) CancelBatch() {
	w.mu.Lock()
	if w.batchCancel != nil {
		w.batchCancel()
	}
	w.mu.Unlock()
}

// OpenInExplorer 在系统文件管理器中打开目标文件或目录。
func OpenInExplorer(target string) error {
	if strings.TrimSpace(target) == "" {
		return fmt.Errorf("路径为空")
	}
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("路径不存在: %w", err)
	}
	switch runtime.GOOS {
	case "windows":
		if !info.IsDir() {
			return exec.Command("explorer.exe", "/select,"+filepath.Clean(target)).Start()
		}
		return exec.Command("explorer.exe", filepath.Clean(target)).Start()
	case "darwin":
		if !info.IsDir() {
			return exec.Command("open", "-R", target).Start()
		}
		return exec.Command("open", target).Start()
	default:
		dir := target
		if !info.IsDir() {
			dir = filepath.Dir(target)
		}
		return exec.Command("xdg-open", dir).Start()
	}
}

func parseLines(raw string) []string {
	parts := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	return filterNonEmpty(parts)
}
