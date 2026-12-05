package mobi

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
)

// epubBook 保存从 EPUB 解析出的元信息、阅读顺序章节、目录项与图片资源。
type epubBook struct {
	Title       string
	Author      string
	Language    string
	Publisher   string
	Date        string
	Description string
	Identifier  string
	CoverHref   string // 相对于 OPF 目录的规范路径
	TOCHref     string // HTML 目录页（若有）
	Spine       []epubChapter
	NavPoints   []epubNavPoint
	Images      map[string][]byte // 规范化后的相对 OPF 路径 -> 原始字节
}

type epubChapter struct {
	ID   string
	Href string // 相对 OPF 目录的规范化路径
	HTML string
}

type epubNavPoint struct {
	Title string
	Href  string // 去除 fragment 后的规范化相对路径
	Frag  string // #fragment
	Depth int
}

type containerXML struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opfPackage struct {
	Metadata struct {
		Titles      []string `xml:"title"`
		Creators    []string `xml:"creator"`
		Languages   []string `xml:"language"`
		Publishers  []string `xml:"publisher"`
		Dates       []string `xml:"date"`
		Description []string `xml:"description"`
		Identifiers []string `xml:"identifier"`
		Metas       []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		TOC      string `xml:"toc,attr"`
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
	Guide struct {
		References []struct {
			Type  string `xml:"type,attr"`
			Title string `xml:"title,attr"`
			Href  string `xml:"href,attr"`
		} `xml:"reference"`
	} `xml:"guide"`
}

type ncxDoc struct {
	NavMap struct {
		Points []ncxNavPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxNavPoint struct {
	Label struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

// readEPUB 读取本地 EPUB 文件并解析出构建 MOBI 所需的全部内容。
func readEPUB(epubPath string) (*epubBook, error) {
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, fmt.Errorf("打开 EPUB 失败: %w", err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))] = f
	}

	readEntry := func(p string) ([]byte, error) {
		p = path.Clean(strings.ReplaceAll(p, "\\", "/"))
		f, ok := files[p]
		if !ok {
			return nil, fmt.Errorf("EPUB 内缺少文件: %s", p)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}

	// 1. 定位 OPF 路径
	opfPath := ""
	if cb, err := readEntry("META-INF/container.xml"); err == nil {
		var c containerXML
		if xml.Unmarshal(stripUTF8BOM(cb), &c) == nil && len(c.Rootfiles) > 0 {
			opfPath = path.Clean(c.Rootfiles[0].FullPath)
		}
	}
	if opfPath == "" {
		for name := range files {
			if strings.HasSuffix(strings.ToLower(name), ".opf") {
				opfPath = name
				break
			}
		}
	}
	if opfPath == "" {
		return nil, fmt.Errorf("EPUB 中未找到 OPF 文件")
	}

	opfRaw, err := readEntry(opfPath)
	if err != nil {
		return nil, fmt.Errorf("读取 OPF 失败: %w", err)
	}
	var pkg opfPackage
	if err := xml.Unmarshal(stripUTF8BOM(opfRaw), &pkg); err != nil {
		return nil, fmt.Errorf("解析 OPF 失败: %w", err)
	}

	opfDir := path.Dir(opfPath)
	resolveZipPath := func(href string) string {
		if opfDir == "." || opfDir == "" {
			return path.Clean(href)
		}
		return path.Clean(path.Join(opfDir, href))
	}

	book := &epubBook{
		Title:       firstNonEmpty(pkg.Metadata.Titles),
		Author:      firstNonEmpty(pkg.Metadata.Creators),
		Language:    firstNonEmpty(pkg.Metadata.Languages),
		Publisher:   firstNonEmpty(pkg.Metadata.Publishers),
		Date:        firstNonEmpty(pkg.Metadata.Dates),
		Description: firstNonEmpty(pkg.Metadata.Description),
		Identifier:  firstNonEmpty(pkg.Metadata.Identifiers),
		Images:      make(map[string][]byte),
	}
	if book.Title == "" {
		book.Title = "Untitled"
	}
	if book.Language == "" {
		book.Language = "zh-CN"
	}

	// 2. 收集 manifest（识别图片、封面与 NCX）
	type manifestEntry struct {
		href      string
		mediaType string
	}
	manifest := make(map[string]manifestEntry, len(pkg.Manifest.Items))
	coverID := ""
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(strings.TrimSpace(m.Name), "cover") && strings.TrimSpace(m.Content) != "" {
			coverID = strings.TrimSpace(m.Content)
			break
		}
	}

	ncxHref := ""
	for _, it := range pkg.Manifest.Items {
		cleanHref := path.Clean(strings.ReplaceAll(it.Href, "\\", "/"))
		manifest[it.ID] = manifestEntry{href: cleanHref, mediaType: strings.ToLower(it.MediaType)}

		if strings.Contains(it.Properties, "cover-image") || (coverID != "" && it.ID == coverID) {
			if strings.HasPrefix(strings.ToLower(it.MediaType), "image/") {
				book.CoverHref = cleanHref
			}
		}
		if strings.HasPrefix(strings.ToLower(it.MediaType), "image/") {
			if raw, rerr := readEntry(resolveZipPath(cleanHref)); rerr == nil && len(raw) > 0 {
				book.Images[cleanHref] = raw
			}
		}
		if it.MediaType == "application/x-dtbncx+xml" || (pkg.Spine.TOC != "" && it.ID == pkg.Spine.TOC) {
			ncxHref = cleanHref
		}
	}

	// 3. 解析 guide 定位 HTML 目录页
	for _, ref := range pkg.Guide.References {
		if strings.EqualFold(ref.Type, "toc") && ref.Href != "" {
			h, _ := splitHref(ref.Href)
			book.TOCHref = path.Clean(h)
			break
		}
	}

	// 4. 按 spine 顺序读取所有 XHTML 章节
	for _, ref := range pkg.Spine.Itemrefs {
		me, ok := manifest[ref.IDRef]
		if !ok {
			continue
		}
		raw, rerr := readEntry(resolveZipPath(me.href))
		if rerr != nil {
			continue
		}
		book.Spine = append(book.Spine, epubChapter{
			ID:   ref.IDRef,
			Href: me.href,
			HTML: string(stripUTF8BOM(raw)),
		})
	}
	if len(book.Spine) == 0 {
		return nil, fmt.Errorf("EPUB spine 中没有可用的章节内容")
	}

	// 5. 解析 NCX 目录（若有）
	if ncxHref != "" {
		if raw, rerr := readEntry(resolveZipPath(ncxHref)); rerr == nil {
			var doc ncxDoc
			if xml.Unmarshal(stripUTF8BOM(raw), &doc) == nil {
				ncxDir := path.Dir(ncxHref)
				flattenNavPoints(&book.NavPoints, doc.NavMap.Points, ncxDir, 0)
			}
		}
	}

	return book, nil
}

func flattenNavPoints(dst *[]epubNavPoint, points []ncxNavPoint, ncxDir string, depth int) {
	for _, np := range points {
		title := strings.TrimSpace(np.Label.Text)
		src := strings.TrimSpace(np.Content.Src)
		if title != "" && src != "" {
			h, frag := splitHref(src)
			if ncxDir != "." && ncxDir != "" {
				h = path.Join(ncxDir, h)
			}
			*dst = append(*dst, epubNavPoint{
				Title: title,
				Href:  path.Clean(h),
				Frag:  frag,
				Depth: depth,
			})
		}
		if len(np.Children) > 0 {
			flattenNavPoints(dst, np.Children, ncxDir, depth+1)
		}
	}
}

func splitHref(src string) (string, string) {
	src = strings.ReplaceAll(src, "\\", "/")
	if idx := strings.IndexByte(src, '#'); idx >= 0 {
		return src[:idx], src[idx+1:]
	}
	return src, ""
}

func firstNonEmpty(list []string) string {
	for _, s := range list {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}
