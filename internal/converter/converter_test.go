package converter

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buglyz/easypub-mygo/internal/txt"
)

// TestConvert_BasicRoundTrip 验证完整转换路径:TXT → EPUB(结构完整,可读,书名正确)。
func TestConvert_BasicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "book.txt")
	content := "序\n　　书名：测试书\n第1章 开端\n　　段落一。\n第2章 发展\n　　段落二。\n"
	if err := os.WriteFile(in, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out := filepath.Join(dir, "out.epub")

	res, err := Convert(Options{
		Input:        in,
		Output:       out,
		Title:        "测试书",
		Author:       "作者",
		TXTOverrides: nil, // 走默认
	})
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if res.EpubPath != out {
		t.Errorf("EpubPath=%s 期望 %s", res.EpubPath, out)
	}
	if res.ChapterCount < 2 {
		t.Errorf("章节数=%d 期望 >=2", res.ChapterCount)
	}
	if !strings.HasPrefix(res.Encoding, "UTF") {
		t.Errorf("Encoding=%s", res.Encoding)
	}

	// 校验 EPUB 可读且结构完整。
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()
	want := map[string]bool{
		"mimetype": false, "META-INF/container.xml": false,
		"OEBPS/content.opf": false, "OEBPS/toc.ncx": false,
		"OEBPS/style.css": false, "OEBPS/cover.html": false,
		"OEBPS/book-toc.html": false,
	}
	for _, f := range r.File {
		if _, ok := want[f.Name]; ok {
			want[f.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("缺失文件: %s", name)
		}
	}
	// 至少应有章节文件。
	hasChapter := false
	for _, f := range r.File {
		if strings.HasPrefix(f.Name, "OEBPS/chapter") {
			hasChapter = true
			break
		}
	}
	if !hasChapter {
		t.Error("无章节文件")
	}
}

func TestConvert_MissingInput(t *testing.T) {
	_, err := Convert(Options{Input: "/no/such/file.txt"})
	if err == nil {
		t.Fatal("期望错误")
	}
}

func TestConvert_AutoInferTitle(t *testing.T) {
	dir := t.TempDir()
	// 首行是"书名:测试书", Title 留空期望被推断。
	in := filepath.Join(dir, "auto.txt")
	content := "书名：自动推断的书名\n第1章 开端\n　　正文。\n"
	if err := os.WriteFile(in, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out := filepath.Join(dir, "auto.epub")
	if _, err := Convert(Options{Input: in, Output: out}); err != nil {
		t.Fatalf("Convert: %v", err)
	}
	// 校验 opf 里标题被正确推断。
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name != "OEBPS/content.opf" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		buf := make([]byte, 4096)
		n, _ := rc.Read(buf)
		rc.Close()
		if !strings.Contains(string(buf[:n]), "自动推断的书名") {
			t.Errorf("书名未推断进入 opf: %s", string(buf[:n]))
		}
		return
	}
	t.Fatal("未找到 content.opf")
}

func TestInferTitle_OnlyBookNamePrefix(t *testing.T) {
	if got := inferTitle("书名：我的书\n正文\n", "x.txt"); got != "我的书" {
		t.Errorf("got=%q", got)
	}
	// 作者行不应被切成书名。
	if got := inferTitle("作者：张三\n正文\n", "x.txt"); got != "作者：张三" {
		t.Errorf("作者行应整行作标题, got=%q", got)
	}
	// 英文 Chapter 冒号不应切。
	if got := inferTitle("Chapter 1: The Beginning\n", "x.txt"); got != "Chapter 1: The Beginning" {
		t.Errorf("got=%q", got)
	}
}

func TestConvert_BadConfigReturnsError(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(in, []byte("第1章\n正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badCfg := filepath.Join(dir, "config.xml")
	if err := os.WriteFile(badCfg, []byte("not-xml<<<"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Convert(Options{
		Input:      in,
		Output:     filepath.Join(dir, "out.epub"),
		ConfigPath: badCfg,
	})
	if err == nil {
		t.Fatal("损坏 config 应返回 error")
	}
}

func TestConvertText_PreservesEncodingAndMarginTopZero(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.epub")
	res, err := ConvertText(context.Background(), Options{
		Input:   "原文件.txt",
		Output:  out,
		BaseDir: dir,
		Title:   "测试",
		CSSOverrides: &CSSOverrides{
			LineHeight:   140,
			FontSize:     110,
			MarginTop:    0,
			MarginTopSet: true,
			Indent:       2,
		},
	}, "第1章 开端\n　　正文。\n", "GBK")
	if err != nil {
		t.Fatalf("ConvertText: %v", err)
	}
	if res.Encoding != "GBK" {
		t.Errorf("Encoding=%q, 期望 GBK", res.Encoding)
	}

	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name != "OEBPS/style.css" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		cssBytes, _ := io.ReadAll(rc)
		rc.Close()
		cssText := string(cssBytes)
		if !strings.Contains(cssText, "margin-top: 0px;") {
			t.Errorf("MarginTop=0 覆盖未生效:\n%s", cssText)
		}
		if !strings.Contains(cssText, "text-indent: 2em;") {
			t.Errorf("Indent 单位应为 em:\n%s", cssText)
		}
		return
	}
	t.Fatal("未找到 OEBPS/style.css")
}

func TestConvertText_InvalidRegexReturnsInputError(t *testing.T) {
	dir := t.TempDir()
	_, err := ConvertText(context.Background(), Options{
		Input:        "a.txt",
		Output:       filepath.Join(dir, "out.epub"),
		BaseDir:      dir,
		TXTOverrides: &txt.Options{SplitMode: 0, FullReg: "[unclosed"},
	}, "正文\n", "UTF-8")
	if err == nil {
		t.Fatal("非法正则应报错")
	}
	var inErr *InputError
	if !errors.As(err, &inErr) {
		t.Errorf("非法正则应返回 *InputError, got %T: %v", err, err)
	}
}
