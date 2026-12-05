package txt

import (
	"fmt"
	"regexp"
	"strings"
)

// cnNum 中文/阿拉伯章节数字字符类（含大写数字与〇）。
const cnNum = `0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟`

// DefaultRegExps 是 AutoMark=true 时使用的内建章节识别正则列表。
var DefaultRegExps = []string{
	// —— 固定特称 / 书衣信息（可带短副标题）——
	`^\s*[【\[\(（「『]?[☆★※◆■●▲▼＊*]*\s*(内容简介|作品简介|作品简评|作品相关|作品强推|作者简介|编辑推荐|编辑评价|文案|简介|导读|楔子|引子|引言|前言|自序|代序|序章|序言?|序曲|序[0-9` + cnNum + `]|正文|后记|尾声|终章|终卷|结局|番外篇?|外传|特别篇|加笔|感言|完结感言|作者的话|写在前面|写在后面|写在最后|附录|卷首语?|卷末|上部|中部|下部|上篇|中篇|下篇|第一部|第二部|第三部|第四部|第五部)\s*[】\]\)）」』]?[☆★※◆■●▲▼＊*]*([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 第N章 / 第N话 / 第N篇（允许无空格短标题，禁句号）——
	`^\s*[【\[\(（「『]?第\s*[` + cnNum + `]+\s*[章话篇][】\]\)）」』]?([:：、．.·—\-~\s　].{0,40}|[^。！？!?；;\n]{0,30})?$`,

	// —— 第N回/节/部/集/卷/幕/讲（必须分隔或行尾，防「回合/节课」）——
	`^\s*[【\[\(（「『]?第\s*[` + cnNum + `]+\s*[回节部集卷幕讲][】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 第N部分 ——
	`^\s*[【\[\(（「『]?第\s*[` + cnNum + `]+\s*部分[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 卷N / 卷N 标题（无「第」）——
	`^\s*[【\[\(（「『]?卷\s*[` + cnNum + `]+[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 卷之一 / 章之一 等文言编号 ——
	`^\s*[【\[\(（「『]?[章节卷]\s*之\s*[` + cnNum + `]+[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 英文 Chapter / Ch. / CHAPTER + 阿拉伯或罗马数字 ——
	`(?i)^\s*Chapter\s+[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,
	`(?i)^\s*Ch\.?\s*[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,

	// —— 英文 Part / Volume / Vol. ——
	`(?i)^\s*Part\s+[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,
	`(?i)^\s*(Volume|Vol\.?)\s*[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,

	// —— 英文固定特称 ——
	`(?i)^\s*(Prologue|Epilogue|Interlude|Afterword|Preface|Foreword|Appendix|Introduction|Postscript|Extra|Side\s*Story)([:：.·—\-~\s].{0,60})?$`,
}

// defaultCompiledRegExps 在包初始化时预编译 DefaultRegExps，避免每次 Parse 重复编译。
var defaultCompiledRegExps = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(DefaultRegExps))
	for _, s := range DefaultRegExps {
		out = append(out, regexp.MustCompile(s))
	}
	return out
}()

// buildPatterns 构建章节切分正则集合。
func buildPatterns(opt Options) ([]*regexp.Regexp, error) {
	var pats []*regexp.Regexp
	if opt.FullReg != "" {
		p, err := regexp.Compile(opt.FullReg)
		if err != nil {
			return nil, fmt.Errorf("完整正则编译失败: %w", err)
		}
		pats = append(pats, p)
	}
	if opt.SimpleRegP1 != "" || opt.SimpleRegP3 != "" {
		p, err := buildSimplePattern(opt)
		if err != nil {
			return nil, err
		}
		if p != nil {
			pats = append(pats, p)
		}
	}
	for _, s := range opt.AdditionalReg {
		if s == "" {
			continue
		}
		p, err := regexp.Compile(s)
		if err != nil {
			return nil, fmt.Errorf("附加正则编译失败: %w", err)
		}
		pats = append(pats, p)
	}
	if opt.AutoMark || len(pats) == 0 {
		pats = append(pats, defaultCompiledRegExps...)
	}
	return pats, nil
}

// buildSimplePattern 由简易三段式参数合成正则。
func buildSimplePattern(opt Options) (*regexp.Regexp, error) {
	p1 := opt.SimpleRegP1
	if p1 == "" {
		return nil, nil
	}
	digits := "0123456789"
	if opt.SimpleRegP2 == 1 {
		digits = "一二三四五六七八九十零〇百千两"
	}
	p3 := opt.SimpleRegP3
	if opt.SimpleRegExt != "" {
		p3 = "[" + stripClass(p3) + stripClass(opt.SimpleRegExt) + "]"
	}
	lead := ""
	if opt.SimpleRegLeadingSpace {
		lead = `\s*`
	}
	expr := `^` + lead + p1 + "[" + digits + "]+" + p3 + `.*`
	p, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("简易正则编译失败: %w", err)
	}
	return p, nil
}

// stripClass 从 "[章回卷节集部]" 形式提取内部字符。
func stripClass(s string) string {
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	return s
}
