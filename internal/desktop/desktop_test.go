package desktop

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/theme"
)

var minimalPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	cfg := svc.LoadConfig()
	cfg.Split.Mode = "simple"
	cfg.Split.SimpleRegP1 = "[第]"
	cfg.Split.SimpleRegP2 = 1
	cfg.Style.LineHeight = 150
	cfg.Style.Indent = 2.0
	cfg.Advanced.AlwaysOnTop = true

	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	reloaded := svc.LoadConfig()
	if reloaded.Split.Mode != "simple" || reloaded.Split.SimpleRegP2 != 1 {
		t.Errorf("Split 未正确往返: %+v", reloaded.Split)
	}
	if reloaded.Style.LineHeight != 150 || reloaded.Style.Indent != 2.0 {
		t.Errorf("Style 未正确往返: %+v", reloaded.Style)
	}
	if !reloaded.Advanced.AlwaysOnTop {
		t.Errorf("AlwaysOnTop 未保存")
	}
}

func TestChapterEditingAndCustomCoverConvert(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	txtPath := filepath.Join(dir, "novel.txt")
	raw := strings.Join([]string{
		"书名：桌面测试书",
		"第1章 初遇",
		"　　第一段内容。",
		"第2章 误切的短章",
		"　　这行应该并入第一章。",
		"第3章 广告章",
		"　　这章会被彻底删除。",
		"第4章 终局",
		"　　最后一段。",
	}, "\n")
	if err := os.WriteFile(txtPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	coverPath := filepath.Join(dir, "cover.png")
	if err := os.WriteFile(coverPath, minimalPNG, 0o644); err != nil {
		t.Fatal(err)
	}

	cover, err := svc.LoadCoverPreview(coverPath)
	if err != nil || cover == nil || cover.Image == nil {
		t.Fatalf("LoadCoverPreview 失败: err=%v cover=%+v", err, cover)
	}

	loaded, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatalf("LoadTxtFile: %v", err)
	}
	if loaded.InferredTitle != "桌面测试书" {
		t.Errorf("推断书名=%q, 期望 桌面测试书", loaded.InferredTitle)
	}

	cfg := svc.LoadConfig()
	chs, err := svc.DetectChapters(cfg.Split)
	if err != nil {
		t.Fatalf("DetectChapters: %v", err)
	}
	if len(chs) != 5 {
		t.Fatalf("章节数=%d, 期望 5: %+v", len(chs), chs)
	}

	chs[1].Title = "第一章 改名后"
	chs[2].State = "excluded"
	chs[3].State = "purged"

	preview, err := svc.GetChapterPreview(chs[1], cfg.Split)
	if err != nil || len(preview.Paragraphs) == 0 {
		t.Fatalf("GetChapterPreview 失败: err=%v preview=%+v", err, preview)
	}

	outEpub := filepath.Join(dir, "out.epub")
	res, err := svc.ConvertCurrent(context.Background(), ConvertRequest{
		Title:          loaded.InferredTitle,
		Author:         "测试作者",
		OutputPath:     outEpub,
		CoverImagePath: coverPath,
		Split:          cfg.Split,
		Style:          cfg.Style,
		Advanced:       cfg.Advanced,
		Chapters:       chs,
	})
	if err != nil {
		t.Fatalf("ConvertCurrent: %v", err)
	}

	r, err := zip.OpenReader(res.EpubPath)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()

	entries := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		entries[f.Name] = string(b)
	}

	if _, ok := entries["OEBPS/cover.png"]; !ok {
		t.Errorf("EPUB 缺少自定义封面 OEBPS/cover.png")
	}
	if !strings.Contains(entries["OEBPS/cover.html"], `src="cover.png"`) {
		t.Errorf("cover.html 未引用 cover.png: %s", entries["OEBPS/cover.html"])
	}
	if !strings.Contains(entries["OEBPS/book-toc.html"], "第一章 改名后") {
		t.Errorf("重命名标题未写入目录: %s", entries["OEBPS/book-toc.html"])
	}
	if strings.Contains(entries["OEBPS/book-toc.html"], "误切的短章") {
		t.Errorf("excluded 章节不应出现在目录中")
	}
	if !strings.Contains(entries["OEBPS/chapter1.html"], "这行应该并入第一章") {
		t.Errorf("excluded 章节正文应并入上一章: %s", entries["OEBPS/chapter1.html"])
	}
	for name, body := range entries {
		if strings.HasPrefix(name, "OEBPS/chapter") && strings.Contains(body, "这章会被彻底删除") {
			t.Errorf("purged 章节正文不应出现在产物 %s 中", name)
		}
	}
}

func TestInsertChapterAtLine(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	txtPath := filepath.Join(dir, "insert.txt")
	raw := "第1章 开端\n段落一\n手动切分点\n段落二\n"
	if err := os.WriteFile(txtPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadTxtFile(txtPath); err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()
	chs, err := svc.DetectChapters(cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.InsertChapterAtLine(chs, 3, "第2章 手动插入", cfg.Split)
	if err != nil {
		t.Fatalf("InsertChapterAtLine: %v", err)
	}
	if len(updated) != 2 || updated[1].Title != "第2章 手动插入" || updated[1].StartLine != 3 {
		t.Fatalf("插入结果异常: %+v", updated)
	}
}

func TestBatchProgressCallback(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		content := "第1章 开始\n正文内容。\n"
		if err := os.WriteFile(filepath.Join(inDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewService("test", dir)
	var callbacks atomic.Int64
	resp, err := svc.RunBatchConvert(context.Background(), BatchRequest{
		InputDir:  inDir,
		OutputDir: outDir,
		Jobs:      2,
	}, func(done, total int, item BatchItemResult) {
		callbacks.Add(1)
	})
	if err != nil {
		t.Fatalf("RunBatchConvert: %v", err)
	}
	if resp.Total != 2 || resp.Succeeded != 2 || callbacks.Load() != 2 {
		t.Fatalf("批量结果或进度回调异常: resp=%+v callbacks=%d", resp, callbacks.Load())
	}
}

func TestHeadlessNativeUIRender(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)
	appUI := NewAppUI(ws)

	renderFrame := func() {
		img := ui.Render(func(c *ui.Context) {
			theme.Apply(c)
			ui.Row(c).Fill().Children(func() {
				ui.Column(c).Width(208).FillHeight().Children(func() {
					appUI.BuildLeftHeader(c)
					ui.Box(c).FillWidth().Grow(1).Children(func() {
						appUI.BuildSidebar(c)
					})
					ui.Row(c).FillWidth().Height(36).PaddingX(8).Children(func() {
						appUI.BuildLeftToolbar(c)
					})
				})
				ui.Column(c).Grow(1).FillHeight().Children(func() {
					ui.Row(c).FillWidth().Height(40).PaddingX(16).AlignItems(ui.Center).Children(func() {
						appUI.BuildContentTitle(c)
					})
					ui.Box(c).FillWidth().Grow(1).Children(func() {
						appUI.BuildContent(c)
					})
				})
			})
		}, 1160, 780, 1)
		if img == nil || img.Bounds().Dx() != 1160 || img.Bounds().Dy() != 780 {
			t.Fatalf("无头渲染输出尺寸异常: %+v", img)
		}
	}

	// 1. 空态遍历 5 个页面
	for _, p := range []string{PageOverview, PageChapters, PageStyle, PageBatch, PageSettings} {
		ws.ActivePage = p
		renderFrame()
	}

	// 2. 加载书籍后遍历全部页面与双预览模式
	txtPath := filepath.Join(dir, "ui.txt")
	if err := os.WriteFile(txtPath, []byte("第1章 初遇\n　　正文内容。\n第2章 重逢\n　　更多内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	book, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	chs, err := svc.DetectChapters(ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	prev, err := svc.GetChapterPreview(chs[0], ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	ws.Book = book
	ws.Title = book.InferredTitle
	ws.Chapters = chs
	ws.SelectedChapID = chs[0].ID
	ws.Preview = prev

	for _, p := range []string{PageOverview, PageChapters, PageStyle, PageBatch, PageSettings} {
		ws.ActivePage = p
		appUI.previewModeTab = 0
		renderFrame()
	}
	ws.ActivePage = PageChapters
	appUI.previewModeTab = 1
	renderFrame()

	// 3. 分章规则弹窗与插章弹窗渲染
	ws.ShowSplitRuleDialog = true
	renderFrame()
	ws.ShowSplitRuleDialog = false
	ws.ShowInsertDialog = true
	renderFrame()
}
