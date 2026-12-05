package mobi

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// flattenedBook 保存扁平化后的 MOBI HTML 字节流、精确目录偏移与有序图片列表。
type flattenedBook struct {
	HTML         []byte
	NCXEntries   []ncxIndexEntry
	Images       [][]byte // 有序图片（若存在封面图，则 Images[0] 为封面图）
	HasCoverImg  bool
	TOCOffset    int // guide toc 偏移，-1 表示无
	TextOffset   int // guide text 偏移（阅读起始位置）
}

type ncxIndexEntry struct {
	Offset int
	Length int
	Label  string
	Depth  int
}

var (
	reBodyExtract = regexp.MustCompile(`(?is)<body[^>]*>(.*?)</body>`)
	reImgTag      = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	reSrcAttr     = regexp.MustCompile(`(?is)\bsrc\s*=\s*["']([^"']+)["']`)
	reAnchorHref  = regexp.MustCompile(`(?is)<a\b([^>]*?)\bhref\s*=\s*["']([^"']+)["']([^>]*)>`)
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reIDAttr      = regexp.MustCompile(`(?is)\bid\s*=\s*["']([^"']+)["']`)
)

// flattenBookToMOBIHTML 将 EPUB 的多章 XHTML 合并为标准 MOBI6 HTML，并完成 10 位 filepos 回填。
func flattenBookToMOBIHTML(book *epubBook) *flattenedBook {
	// 1. 确定图片资源顺序：封面图固定在索引 0（对应 recindex="00001"）
	imgIndex := make(map[string]int) // href -> 1-based recindex
	var orderedImages [][]byte
	hasCover := false

	if book.CoverHref != "" {
		if raw, ok := book.Images[book.CoverHref]; ok && len(raw) > 0 {
			orderedImages = append(orderedImages, raw)
			imgIndex[book.CoverHref] = 1
			hasCover = true
		}
	}

	registerImage := func(chapterHref, rawSrc string) int {
		if strings.HasPrefix(strings.ToLower(rawSrc), "http://") ||
			strings.HasPrefix(strings.ToLower(rawSrc), "https://") ||
			strings.HasPrefix(strings.ToLower(rawSrc), "data:") {
			return 0
		}
		h, _ := splitHref(rawSrc)
		dir := path.Dir(chapterHref)
		resolved := path.Clean(h)
		if dir != "." && dir != "" {
			resolved = path.Clean(path.Join(dir, h))
		}
		if idx, ok := imgIndex[resolved]; ok {
			return idx
		}
		raw, ok := book.Images[resolved]
		if !ok || len(raw) == 0 {
			return 0
		}
		orderedImages = append(orderedImages, raw)
		idx := len(orderedImages)
		imgIndex[resolved] = idx
		return idx
	}

	// 2. 第一遍拼装：用固定宽度 10 位占位符（__FP:XXXXXXXXXX__ 长度正好匹配 filepos=0000000000）
	// 使得第二遍原位字节替换时，所有后续偏移量完全不变！
	type pendingLink struct {
		placeholder string
		targetHref  string
	}
	var links []pendingLink
	placeholderSeq := 0
	makePlaceholder := func(target string) string {
		placeholderSeq++
		// 必须严格 18 字节：与 `filepos=0000000000`（18 字节）等长！
		ph := fmt.Sprintf("filepos=P%09d", placeholderSeq)
		links = append(links, pendingLink{placeholder: ph, targetHref: target})
		return ph
	}

	// 预先决定 guide 中 toc / text 占位符
	tocTarget := book.TOCHref
	if tocTarget == "" {
		for _, ch := range book.Spine {
			if strings.Contains(strings.ToLower(ch.Href), "toc") {
				tocTarget = ch.Href
				break
			}
		}
	}
	textTarget := ""
	for _, ch := range book.Spine {
		low := strings.ToLower(ch.Href)
		if strings.Contains(low, "cover") || low == strings.ToLower(tocTarget) {
			continue
		}
		textTarget = ch.Href
		break
	}
	if textTarget == "" && len(book.Spine) > 0 {
		textTarget = book.Spine[0].Href
	}

	var sb strings.Builder
	sb.WriteString("<html><head>")
	sb.WriteString("<guide>")
	tocPH := ""
	if tocTarget != "" {
		tocPH = makePlaceholder(tocTarget)
		sb.WriteString(`<reference title="Table Of Contents" type="toc" `)
		sb.WriteString(tocPH)
		sb.WriteString(` />`)
	}
	textPH := makePlaceholder(textTarget)
	sb.WriteString(`<reference title="Beginning" type="text" `)
	sb.WriteString(textPH)
	sb.WriteString(` />`)
	sb.WriteString("</guide></head><body>")

	chapterOffsets := make(map[string]int, len(book.Spine))
	chapterEnds := make(map[string]int, len(book.Spine))
	anchorOffsets := make(map[string]int)

	for i, ch := range book.Spine {
		if i > 0 {
			sb.WriteString("<mbp:pagebreak/>")
		}
		startOff := sb.Len()
		chapterOffsets[ch.Href] = startOff

		body := extractBodyHTML(ch.HTML)
		body = reScriptStyle.ReplaceAllString(body, "")
		body = reHTMLComment.ReplaceAllString(body, "")

		// 替换图片标签为 MOBI recindex
		body = reImgTag.ReplaceAllStringFunc(body, func(tag string) string {
			m := reSrcAttr.FindStringSubmatch(tag)
			if len(m) < 2 {
				return ""
			}
			recIdx := registerImage(ch.Href, m[1])
			if recIdx <= 0 {
				return ""
			}
			return fmt.Sprintf(`<img recindex="%05d" align="baseline"/>`, recIdx)
		})

		// 替换内部链接 href 为等长 filepos 占位符
		chDir := path.Dir(ch.Href)
		body = reAnchorHref.ReplaceAllStringFunc(body, func(tag string) string {
			m := reAnchorHref.FindStringSubmatch(tag)
			if len(m) < 4 {
				return tag
			}
			href := strings.TrimSpace(m[2])
			low := strings.ToLower(href)
			if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") {
				return tag
			}
			target := resolveInternalHref(chDir, ch.Href, href)
			ph := makePlaceholder(target)
			return fmt.Sprintf(`<a%s %s%s>`, m[1], ph, m[3])
		})

		// 记录本章节内所有带 id="..." 元素的精确字节偏移（用于 href="#frag" 跳转）
		for _, loc := range reIDAttr.FindAllStringSubmatchIndex(body, -1) {
			if len(loc) >= 4 {
				idVal := body[loc[2]:loc[3]]
				if idVal != "" {
					anchorOffsets[ch.Href+"#"+idVal] = startOff + loc[0]
				}
			}
		}

		sb.WriteString(body)
		chapterEnds[ch.Href] = sb.Len()
	}

	sb.WriteString("</body></html>")
	rawHTML := sb.String()

	// 3. 第二遍等长回填：把所有占位符替换为精确 10 位十进制 filepos
	resolveOffset := func(target string) int {
		if off, ok := anchorOffsets[target]; ok {
			return off
		}
		h, _ := splitHref(target)
		if off, ok := chapterOffsets[path.Clean(h)]; ok {
			return off
		}
		return chapterOffsets[textTarget]
	}

	replacements := make([]string, 0, len(links)*2)
	for _, lk := range links {
		off := resolveOffset(lk.targetHref)
		replacements = append(replacements, lk.placeholder, fmt.Sprintf("filepos=%010d", off))
	}
	if len(replacements) > 0 {
		rawHTML = strings.NewReplacer(replacements...).Replace(rawHTML)
	}

	// 4. 构建 NCX 索引条目（优先使用 toc.ncx，缺省时按 spine 生成）
	var ncxEntries []ncxIndexEntry
	if len(book.NavPoints) > 0 {
		for i, np := range book.NavPoints {
			key := np.Href
			if np.Frag != "" {
				key += "#" + np.Frag
			}
			off := resolveOffset(key)
			length := 1
			if endOff, ok := chapterEnds[np.Href]; ok && endOff > off {
				length = endOff - off
			} else if i+1 < len(book.NavPoints) {
				nextKey := book.NavPoints[i+1].Href
				if book.NavPoints[i+1].Frag != "" {
					nextKey += "#" + book.NavPoints[i+1].Frag
				}
				if nextOff := resolveOffset(nextKey); nextOff > off {
					length = nextOff - off
				}
			}
			ncxEntries = append(ncxEntries, ncxIndexEntry{
				Offset: off,
				Length: length,
				Label:  np.Title,
				Depth:  np.Depth,
			})
		}
	} else {
		for idx, ch := range book.Spine {
			off := chapterOffsets[ch.Href]
			endOff := chapterEnds[ch.Href]
			length := endOff - off
			if length <= 0 {
				length = 1
			}
			ncxEntries = append(ncxEntries, ncxIndexEntry{
				Offset: off,
				Length: length,
				Label:  fmt.Sprintf("Chapter %d", idx+1),
				Depth:  0,
			})
		}
	}

	tocOff := -1
	if tocPH != "" {
		tocOff = resolveOffset(tocTarget)
	}

	return &flattenedBook{
		HTML:        []byte(rawHTML),
		NCXEntries:  ncxEntries,
		Images:      orderedImages,
		HasCoverImg: hasCover,
		TOCOffset:   tocOff,
		TextOffset:  resolveOffset(textTarget),
	}
}

func extractBodyHTML(xhtml string) string {
	if m := reBodyExtract.FindStringSubmatch(xhtml); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(xhtml)
}

func resolveInternalHref(chDir, currentHref, rawHref string) string {
	h, frag := splitHref(rawHref)
	var clean string
	if h == "" {
		clean = currentHref
	} else if chDir != "." && chDir != "" {
		clean = path.Clean(path.Join(chDir, h))
	} else {
		clean = path.Clean(h)
	}
	if frag != "" {
		return clean + "#" + frag
	}
	return clean
}
