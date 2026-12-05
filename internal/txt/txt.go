// Package txt 负责将原始 TXT 文本解析为章节列表。
//
// 切章逻辑与 EasyPub v1.50 一致：
//   - 支持三种正则来源：预定义(simple_reg_*)、完整正则(full_reg)、预定义标题附加(AdditionalReg)
//   - 支持自动识别(automark)：内建一组常见中文小说章节正则
//   - 支持删除空行(removeblankline)
//   - 段落保留首行全角空格(\u3000) 作为缩进
//   - 段间可加空行(addspace)
package txt

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/buglyz/easypub-mygo/internal/util"
)

// Chapter 是切分后的一章。
type Chapter struct {
	// Title 章节标题，已去前后空白。若整章无标题则为空。
	Title string `json:"title"`
	// Body 段落列表(已转义、已规范化)，每个元素对应一个 <p>。
	Body []string `json:"body"`
	// StartLine 该章在原始文本中的起始行号(1-based)。
	StartLine int `json:"startLine"`
	// LineCount 该章在原始文本中占据的行数(含标题行)。
	LineCount int `json:"lineCount"`
	// CharCount 正文有效字符数(不含空白与全角缩进)。
	CharCount int `json:"charCount"`
}

// Options 控制解析行为。
type Options struct {
	// SplitMode: 0=按正则切, 1=按字数切, 2=不分章(整本一章)
	SplitMode int
	// SplitCount 按 SplitMode=1 时的每章字数。
	SplitCount int
	// FullReg 完整正则模式串。非空则优先使用。
	FullReg string
	// SimpleRegP1/P2/P3 简易正则三段式：第段(P1) + 数字(P2: 0=阿拉伯,1=中文) + 尾段(P3)
	SimpleRegP1  string
	SimpleRegP2  int
	SimpleRegP3  string
	SimpleRegExt string
	// SimpleRegLeadingSpace 简易正则是否允许行首空白。
	SimpleRegLeadingSpace bool
	// AdditionalReg 预定义标题附加表达式列表。
	AdditionalReg []string
	// AutoMark 自动识别开关。
	AutoMark bool
	// RemoveBlankLine 删除空行。
	RemoveBlankLine bool
	// AddSpace 段间加空行。
	AddSpace bool
	// AddSpaceCount 空行数量。
	AddSpaceCount int
	// ForceEmptyChapter 即使正文为空也保留章节。
	ForceEmptyChapter bool
}

// seg 是一个章节切分点。
type seg struct {
	title string
	start int
}

// Parse 解析 txt 文本，返回章节列表。
// text 应已是 UTF-8、行尾已规范化的文本。
func Parse(text string, opt Options) ([]Chapter, error) {
	// SplitMode 校验：只允许 0/1/2。
	switch opt.SplitMode {
	case 0, 1, 2:
	default:
		return nil, fmt.Errorf("invalid SplitMode %d (允许 0=正则切, 1=按字数切, 2=整本一章)", opt.SplitMode)
	}

	text = util.NormalizeEOL(text)
	lines := strings.Split(text, "\n")

	if opt.SplitMode == 2 {
		return []Chapter{{
			Title:     "",
			Body:      assembleBody(lines, 0, len(lines), opt),
			StartLine: 1,
			LineCount: len(lines),
			CharCount: countBodyRunes(lines, 0, len(lines)),
		}}, nil
	}

	if opt.SplitMode == 1 {
		return splitByCount(lines, opt), nil
	}

	// 构建章节切分正则集合。
	pats, err := buildPatterns(opt)
	if err != nil {
		return nil, err
	}

	var marks []seg
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		same := trim == line
		for _, p := range pats {
			if p.MatchString(line) || (!same && p.MatchString(trim)) {
				marks = append(marks, seg{title: trim, start: i})
				break
			}
		}
	}

	// 无标记：整本作为一章。
	if len(marks) == 0 {
		body := assembleBody(lines, 0, len(lines), opt)
		return []Chapter{{
			Title:     "",
			Body:      body,
			StartLine: 1,
			LineCount: len(lines),
			CharCount: countBodyRunes(lines, 0, len(lines)),
		}}, nil
	}

	// 去重相邻同标题(同一行被多个正则命中)。
	marks = dedupMarks(marks)

	var chapters []Chapter
	// 标题前的引子段落(若有)单独成章。
	if marks[0].start > 0 {
		body := assembleBody(lines, 0, marks[0].start, opt)
		if len(body) > 0 || opt.ForceEmptyChapter {
			chapters = append(chapters, Chapter{
				Title:     "",
				Body:      body,
				StartLine: 1,
				LineCount: marks[0].start,
				CharCount: countBodyRunes(lines, 0, marks[0].start),
			})
		}
	}
	for i, m := range marks {
		end := len(lines)
		if i+1 < len(marks) {
			end = marks[i+1].start
		}
		body := assembleBody(lines, m.start+1, end, opt)
		// 标题行本身若非空也作为正文首段保留(如"序"作为正文首行)。
		// 与样例 epub 对照：chapter0.html 含 "序" 标题且 body 为"书名/作者/简介"，标题行不进 body。
		// 空章保留与否完全由 ForceEmptyChapter 决定，标题命中不再例外强留，
		// 避免 ForceEmptyChapter=false 时仍残留"有标题但 body 为空"的章节。
		if len(body) > 0 || opt.ForceEmptyChapter {
			chapters = append(chapters, Chapter{
				Title:     m.title,
				Body:      body,
				StartLine: m.start + 1,
				LineCount: end - m.start,
				CharCount: countBodyRunes(lines, m.start+1, end),
			})
		}
	}
	if len(chapters) == 0 {
		body := assembleBody(lines, 0, len(lines), opt)
		return []Chapter{{
			Title:     "",
			Body:      body,
			StartLine: 1,
			LineCount: len(lines),
			CharCount: countBodyRunes(lines, 0, len(lines)),
		}}, nil
	}
	return chapters, nil
}

func dedupMarks(marks []seg) []seg {
	if len(marks) == 0 {
		return marks
	}
	// 使用独立底层数组，避免污染调用方切片(防御性)。
	out := make([]seg, 0, len(marks))
	out = append(out, marks[0])
	for _, m := range marks[1:] {
		if m.start == out[len(out)-1].start {
			continue
		}
		out = append(out, m)
	}
	return out
}

// assembleBody 把 lines[start:end] 收尾剪掉空行后，按段组装。
// 每个 <p> 对应一行(或合并连续非空行)。
// 返回 []string{} 而非 nil 以保持空集合语义一致(避免下游 JSON 序列化或 len 比较出现 null/[] 漂移)。
func assembleBody(lines []string, start, end int, opt Options) []string {
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	body := []string{}
	if start >= end {
		return body
	}
	for i := start; i < end; i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if opt.RemoveBlankLine {
				continue
			}
			if opt.AddSpace && len(body) > 0 {
				addCount := opt.AddSpaceCount
				if addCount <= 0 {
					addCount = 1
				}
				for j := 0; j < addCount; j++ {
					body = append(body, "")
				}
				continue
			}
			body = append(body, "")
			continue
		}
		body = append(body, util.EscapeText(line))
	}
	// 去掉末尾空段。
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	return body
}

// splitByCount 按 SplitCount 字数切章：累加每行有效字符数(排除空白行/全角空格)，
// 达到阈值即截断成新章。首段为前置引子，无标记标题。
// 与 EasyPub v1.50 "按字数分章" 行为对齐。
func splitByCount(lines []string, opt Options) []Chapter {
	count := opt.SplitCount
	if count <= 0 {
		// 未配置字数阈值：退化为整本一章，避免无意义切分。
		return []Chapter{{
			Title:     "",
			Body:      assembleBody(lines, 0, len(lines), opt),
			StartLine: 1,
			LineCount: len(lines),
			CharCount: countBodyRunes(lines, 0, len(lines)),
		}}
	}
	var chapters []Chapter
	var curStart int
	var curCount int
	flush := func(end int) {
		body := assembleBody(lines, curStart, end, opt)
		if len(body) > 0 || opt.ForceEmptyChapter {
			chapters = append(chapters, Chapter{
				Title:     fmt.Sprintf("第%d章", len(chapters)+1),
				Body:      body,
				StartLine: curStart + 1,
				LineCount: end - curStart,
				CharCount: countBodyRunes(lines, curStart, end),
			})
		}
		curStart = end
		curCount = 0
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// 有效字数：去全角空格首行缩进后的实际字符数。
		stripped := strings.TrimLeft(trimmed, "\u3000 ")
		curCount += utf8.RuneCountInString(stripped)
		if curCount >= count && i+1 < len(lines) {
			flush(i + 1)
		}
	}
	flush(len(lines))
	if len(chapters) == 0 {
		chapters = append(chapters, Chapter{
			Title:     "",
			Body:      assembleBody(lines, 0, len(lines), opt),
			StartLine: 1,
			LineCount: len(lines),
			CharCount: countBodyRunes(lines, 0, len(lines)),
		})
	}
	return chapters
}

// countBodyRunes 统计 lines[start:end] 中的正文有效字符数（不含行首尾空白及全角空格）。
func countBodyRunes(lines []string, start, end int) int {
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	total := 0
	for i := start; i < end; i++ {
		trimmed := strings.TrimSpace(strings.TrimRight(lines[i], "\r"))
		if trimmed == "" {
			continue
		}
		total += utf8.RuneCountInString(strings.TrimLeft(trimmed, "\u3000 "))
	}
	return total
}

// AssembleBody 导出段落组装逻辑，供桌面端按行号插入/重算章节正文复用。
func AssembleBody(lines []string, start, end int, opt Options) ([]string, int) {
	return assembleBody(lines, start, end, opt), countBodyRunes(lines, start, end)
}

// ReadFileEncoded 读取文件并自动探测编码，额外返回编码名称。
func ReadFileEncoded(path string) (text, enc string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	return util.DetectAndDecode(b)
}
