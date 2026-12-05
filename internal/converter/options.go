package converter

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/buglyz/easypub-mygo/internal/config"
	"github.com/buglyz/easypub-mygo/internal/css"
	"github.com/buglyz/easypub-mygo/internal/mobi"
	"github.com/buglyz/easypub-mygo/internal/txt"
)

func buildTxtOptions(cfg *config.Root) txt.Options {
	if cfg == nil {
		return txt.Options{AutoMark: true, RemoveBlankLine: true, ForceEmptyChapter: true}
	}
	r := cfg.Recent
	return txt.Options{
		SplitMode:             r.SplitMode,
		SplitCount:            r.SplitCount,
		FullReg:               r.FullReg,
		SimpleRegP1:           r.SimpleRegP1,
		SimpleRegP2:           r.SimpleRegP2,
		SimpleRegP3:           r.SimpleRegP3,
		SimpleRegExt:          r.SimpleRegExt,
		SimpleRegLeadingSpace: r.SimpleRegLeadSpace == 1,
		AdditionalReg:         cfg.MyRegExp.AdditionalReg,
		AutoMark:              r.AutoMark == 1,
		RemoveBlankLine:       r.RemoveBlankLine == 1,
		AddSpace:              r.AddSpace == 1,
		AddSpaceCount:         r.AddSpaceCount,
		ForceEmptyChapter:     cfg.Advanced.ForceEmptyChapter == 1,
	}
}

func mergeTxtOptions(base, override txt.Options) txt.Options {
	out := base
	out.SplitMode = override.SplitMode
	out.AutoMark = override.AutoMark
	out.RemoveBlankLine = override.RemoveBlankLine
	out.AddSpace = override.AddSpace
	out.ForceEmptyChapter = override.ForceEmptyChapter
	if override.SplitCount > 0 {
		out.SplitCount = override.SplitCount
	}
	if override.AddSpaceCount > 0 {
		out.AddSpaceCount = override.AddSpaceCount
	}
	if override.FullReg != "" {
		out.FullReg = override.FullReg
	}
	if override.SimpleRegP1 != "" {
		out.SimpleRegP1 = override.SimpleRegP1
		out.SimpleRegP2 = override.SimpleRegP2
		out.SimpleRegP3 = override.SimpleRegP3
		out.SimpleRegExt = override.SimpleRegExt
		out.SimpleRegLeadingSpace = override.SimpleRegLeadingSpace
	}
	if len(override.AdditionalReg) > 0 {
		out.AdditionalReg = override.AdditionalReg
	}
	return out
}

func applyCSSOverrides(o *css.Options, cfg *config.Root) {
	r := cfg.Recent
	if r.LineHeight > 0 {
		o.LineHeight = r.LineHeight
	}
	if r.FontSize > 0 {
		o.FontSize = r.FontSize
	}
	if r.MarginTop > 0 {
		o.MarginTop = r.MarginTop
	}
	if r.TextAlign >= 0 && r.TextAlign <= 3 {
		o.TextAlign = r.TextAlign
	}
	if r.Indent > 0 {
		o.Indent = float64(r.Indent) / 10.0
	}
}

func applyCSSOverrideValues(o *css.Options, c CSSOverrides) {
	if c.LineHeight > 0 {
		o.LineHeight = c.LineHeight
	}
	if c.FontSize > 0 {
		o.FontSize = c.FontSize
	}
	if c.MarginTopSet || c.MarginTop > 0 {
		o.MarginTop = c.MarginTop
	}
	if c.TextAlign >= 0 && c.TextAlign <= 3 {
		o.TextAlign = c.TextAlign
	}
	if c.Indent > 0 {
		o.Indent = c.Indent
	}
}

func buildMobiOptions(cfg *config.Root) mobi.Options {
	if cfg == nil {
		return mobi.Options{Compress: 1}
	}
	return mobi.Options{
		Compress: cfg.Advanced.KindleGenCompress,
	}
}

func resolveFontSrcs(cfg *config.Root, cfgDir, erPath string, fontIdx int) []string {
	var fontSrcs []string
	p := erPath
	if p == "" {
		name := "ereaders.xml"
		if cfg != nil && cfg.EReadersConfig != "" {
			name = cfg.EReadersConfig
		}
		p = filepath.Join(cfgDir, name)
	}
	if fileExists(p) {
		er, err := config.LoadEReadersFile(p)
		if err == nil && len(er.Models) > 0 {
			idx := fontIdx
			if idx < 0 || idx >= len(er.Models) || len(er.Models[idx].Fonts) == 0 {
				idx = 0
				for i, m := range er.Models {
					if len(m.Fonts) > 0 {
						idx = i
						break
					}
				}
			}
			fontSrcs = er.Models[idx].Fonts
		}
	}
	if len(fontSrcs) == 0 {
		fontSrcs = []string{
			"res:///system/fonts/DroidSansFallback.ttf",
			"res:///ebook/fonts/../../system/fonts/DroidSansFallback.ttf",
		}
	}
	return fontSrcs
}

// InferTitle 从正文首个非空行或文件名推断书名，供 CLI/桌面端复用。
func InferTitle(text, path string) string {
	return inferTitle(text, path)
}

func inferTitle(text, path string) string {
	prefixes := []string{"书名：", "书名:", "题目：", "题目:", "Title:", "Title：", "TITLE:", "TITLE："}
	rest := text
	for len(rest) > 0 {
		var line string
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			rest = rest[idx+1:]
		} else {
			line = rest
			rest = ""
		}
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(t, p) {
				v := strings.TrimSpace(t[len(p):])
				if v != "" {
					return v
				}
			}
		}
		return t
	}
	b := filepath.Base(path)
	ext := filepath.Ext(b)
	return strings.TrimSuffix(b, ext)
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
