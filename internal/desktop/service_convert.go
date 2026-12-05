package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/buglyz/easypub-mygo/internal/batch"
	"github.com/buglyz/easypub-mygo/internal/converter"
	"github.com/buglyz/easypub-mygo/internal/txt"
)

// ConvertCurrent 将当前加载的 TXT（结合章节管理器中的编辑结果）生成 EPUB/MOBI。
func (s *Service) ConvertCurrent(ctx context.Context, req ConvertRequest) (*ConvertResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.RLock()
	srcPath := s.currentPath
	enc := s.currentEnc
	text := s.currentText
	lines := s.lines
	s.mu.RUnlock()

	if srcPath == "" || text == "" {
		return nil, fmt.Errorf("请先导入 TXT 文件")
	}

	start := time.Now()
	outPath := resolveOutputPath(srcPath, req.OutputPath, req.Advanced)
	txtOpt := splitConfigToTxtOptions(req.Split)

	var chaptersOverride []txt.Chapter
	if len(req.Chapters) > 0 {
		chaptersOverride = buildEditedChapters(lines, req.Chapters, req.Split, txtOpt)
		if len(chaptersOverride) == 0 {
			return nil, fmt.Errorf("所有章节均已被彻底删除，至少需要保留一章正文")
		}
	}

	cfg := s.LoadConfig()
	co := converter.Options{
		Input:             srcPath,
		Output:            outPath,
		Title:             strings.TrimSpace(req.Title),
		Author:            strings.TrimSpace(req.Author),
		BaseDir:           s.workDir,
		EReadersPath:      cfg.EReadersPath,
		FontIndex:         req.Style.FontIndex,
		EnableMobi:        req.Advanced.EnableMobi,
		Quiet:             true,
		CoverImagePath:    strings.TrimSpace(req.CoverImagePath),
		ChaptersOverride:  chaptersOverride,
		TXTOverrides:      &txtOpt,
		KindleGenExe:      strings.TrimSpace(req.Advanced.KindleGenExe),
		KindleGenCompress: req.Advanced.KindleGenCompress,
		KindleGenOption:   strings.TrimSpace(req.Advanced.KindleGenOption),
		CSSOverrides: &converter.CSSOverrides{
			LineHeight:   req.Style.LineHeight,
			FontSize:     req.Style.FontSize,
			MarginTop:    req.Style.MarginTop,
			MarginTopSet: true,
			TextAlign:    req.Style.TextAlign,
			Indent:       req.Style.Indent,
		},
	}

	res, err := converter.ConvertText(ctx, co, text, enc)
	if err != nil {
		return nil, err
	}
	return &ConvertResponse{
		EpubPath:     res.EpubPath,
		MobiPath:     res.MobiPath,
		ChapterCount: res.ChapterCount,
		Encoding:     res.Encoding,
		DurationMs:   time.Since(start).Milliseconds(),
	}, nil
}

// RunBatchConvert 执行批量目录并发转换，并支持通过 onProgress 实时回报逐文件状态。
func (s *Service) RunBatchConvert(
	ctx context.Context,
	req BatchRequest,
	onProgress func(done, total int, item BatchItemResult),
) (*BatchResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(req.InputDir) == "" {
		return nil, fmt.Errorf("请选择输入目录")
	}
	start := time.Now()
	jobs := req.Jobs
	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}

	outDir := strings.TrimSpace(req.OutputDir)
	if outDir == "" {
		outDir = req.InputDir
	}

	cfgPath := strings.TrimSpace(req.ConfigPath)
	if cfgPath != "" && !fileExists(cfgPath) {
		cfgPath = ""
	}
	erPath := strings.TrimSpace(req.EReadersPath)
	if erPath != "" && !fileExists(erPath) {
		erPath = ""
	}

	results, err := batch.RunContext(ctx, batch.Options{
		InputDir:     req.InputDir,
		OutputDir:    outDir,
		Author:       strings.TrimSpace(req.Author),
		ConfigPath:   cfgPath,
		EReadersPath: erPath,
		FontIndex:    req.FontIndex,
		EnableMobi:   req.EnableMobi,
		Quiet:        true,
		SkipExisting: req.SkipExisting,
		Jobs:         jobs,
		OnProgress: func(done, total int, r batch.Result) {
			if onProgress != nil {
				onProgress(done, total, batchResultToItem(r))
			}
		},
	})
	if err != nil {
		return nil, err
	}

	resp := &BatchResponse{
		OutputDir:  outDir,
		Total:      len(results),
		DurationMs: time.Since(start).Milliseconds(),
		Items:      make([]BatchItemResult, 0, len(results)),
	}
	for _, r := range results {
		item := batchResultToItem(r)
		switch item.Status {
		case "ok":
			resp.Succeeded++
		case "skipped":
			resp.Skipped++
		default:
			resp.Failed++
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, nil
}

func batchResultToItem(r batch.Result) BatchItemResult {
	item := BatchItemResult{
		Input:    r.Input,
		FileName: filepath.Base(r.Input),
		Output:   r.Output,
		Encoding: r.Encoding,
		Chapters: r.Chapters,
	}
	switch {
	case r.Err == nil:
		item.Status = "ok"
	case errors.Is(r.Err, batch.ErrSkipped):
		item.Status = "skipped"
		item.Error = "目标已存在，已跳过"
	default:
		item.Status = "failed"
		item.Error = r.Err.Error()
	}
	return item
}

func buildEditedChapters(lines []string, items []ChapterItem, cfg SplitConfig, opt txt.Options) []txt.Chapter {
	var out []txt.Chapter
	for _, it := range items {
		if it.State == "purged" {
			continue
		}
		startIdx, endIdx := clampLineRange(it.StartLine, it.EndLine, len(lines))

		if it.State == "excluded" {
			body, count := txt.AssembleBody(lines, startIdx, endIdx, opt)
			if len(body) == 0 {
				continue
			}
			if len(out) > 0 {
				last := &out[len(out)-1]
				last.Body = append(last.Body, body...)
				last.LineCount += endIdx - startIdx
				last.CharCount += count
			} else {
				out = append(out, txt.Chapter{
					Title:     "",
					Body:      body,
					StartLine: startIdx + 1,
					LineCount: endIdx - startIdx,
					CharCount: count,
				})
			}
			continue
		}

		bodyStart := startIdx
		if strings.TrimSpace(it.Title) != "" && cfg.Mode != "count" && cfg.Mode != "whole" && startIdx < endIdx {
			bodyStart = startIdx + 1
		}
		body, count := txt.AssembleBody(lines, bodyStart, endIdx, opt)
		if len(body) == 0 && !opt.ForceEmptyChapter {
			continue
		}
		out = append(out, txt.Chapter{
			Title:     strings.TrimSpace(it.Title),
			Body:      body,
			StartLine: startIdx + 1,
			LineCount: endIdx - startIdx,
			CharCount: count,
		})
	}
	return out
}

func resolveOutputPath(srcPath, explicitOut string, adv AdvancedConfig) string {
	if strings.TrimSpace(explicitOut) != "" {
		p := strings.TrimSpace(explicitOut)
		if !strings.HasSuffix(strings.ToLower(p), ".epub") {
			p += ".epub"
		}
		return p
	}
	stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	outDir := filepath.Dir(srcPath)
	if !adv.OutputToSrc && strings.TrimSpace(adv.OutputFolder) != "" {
		outDir = strings.TrimSpace(adv.OutputFolder)
	}
	return filepath.Join(outDir, stem+".epub")
}
