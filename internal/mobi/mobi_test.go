package mobi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitExtraOptions_RejectsShellMeta(t *testing.T) {
	cases := []string{
		"-c1; rm -rf /",
		"-o $(whoami)",
		"a|b",
		"x > y",
		"a`b`",
	}
	for _, c := range cases {
		if _, err := splitExtraOptions(c); err == nil {
			t.Errorf("应拒绝含 shell 元字符的参数: %q", c)
		}
	}
}

func TestSplitExtraOptions_OK(t *testing.T) {
	got, err := splitExtraOptions("-c1 -verbose")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(got) != 2 || got[0] != "-c1" || got[1] != "-verbose" {
		t.Errorf("got=%v", got)
	}
}

func TestMobiPathFor(t *testing.T) {
	if got := mobiPathFor("a/b/book.epub"); got != "a/b/book.mobi" {
		t.Errorf("got=%s", got)
	}
}

func TestPalmDOCRoundTrip(t *testing.T) {
	samples := []string{
		"",
		"Hello World! Hello World! Hello World!",
		"　　深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。深秋的细雨落了整整一夜。",
		strings.Repeat("<p>测试中文与 ASCII mixed 1234567890   spaced words.</p>\n", 80),
	}
	for idx, s := range samples {
		in := []byte(s)
		comp := compressPalmDOC(in)
		dec, err := decompressPalmDOC(comp)
		if err != nil {
			t.Fatalf("sample[%d] decompress err: %v", idx, err)
		}
		if !bytes.Equal(in, dec) {
			t.Fatalf("sample[%d] mismatch: got len=%d want len=%d", idx, len(dec), len(in))
		}
	}
}

func TestHuffDicRoundTrip(t *testing.T) {
	text := strings.Repeat("<html><body><h2>第1章 秋雨入长安</h2><p>　　深秋的细雨落了整整一夜，青石板泛着微光。Hello Kindle HUFF/CDIC!</p></body></html>\n", 45)
	chunks := splitUTF8Chunks([]byte(text), palmDOCRecordSize)
	enc, err := buildHuffDic(chunks)
	if err != nil {
		t.Fatalf("buildHuffDic: %v", err)
	}
	if len(enc.huffRecord) != 2584 {
		t.Fatalf("HUFF 长度=%d, 期望 2584", len(enc.huffRecord))
	}

	var rebuilt bytes.Buffer
	totalComp := 0
	for i, ch := range chunks {
		comp := enc.compressChunk(ch)
		totalComp += len(comp)
		dec, err := decompressHuffDic(enc.huffRecord, enc.cdicRecords, comp)
		if err != nil {
			t.Fatalf("chunk[%d] decompressHuffDic: %v", i, err)
		}
		if !bytes.Equal(ch, dec) {
			t.Fatalf("chunk[%d] mismatch: got=%d want=%d", i, len(dec), len(ch))
		}
		rebuilt.Write(dec)
	}
	if rebuilt.String() != text {
		t.Fatalf("拼接还原文本不一致")
	}
	if totalComp >= len(text) {
		t.Errorf("HUFF/CDIC 未达到压缩效果: comp=%d raw=%d", totalComp, len(text))
	}
}

func TestConvertBuiltin_AllCompressionModesAndCover(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "novel.epub")
	writeTestEPUBWithCover(t, epubPath)

	for _, mode := range []int{0, 1, 2} {
		outMobi, err := ConvertContext(context.Background(), Options{Compress: mode}, dir, epubPath)
		if err != nil {
			t.Fatalf("mode=%d ConvertContext 失败: %v", mode, err)
		}
		data, err := os.ReadFile(outMobi)
		if err != nil {
			t.Fatalf("读取产物失败: %v", err)
		}
		verifyMOBIStructure(t, data, mode)
	}
}

func writeTestEPUBWithCover(t *testing.T, epubPath string) {
	t.Helper()
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 120, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 120; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 180, G: 90, B: 60, A: 255})
		}
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	addFile := func(name string, body []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}

	addFile("mimetype", []byte("application/epub+zip"))
	addFile("META-INF/container.xml", []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))
	addFile("OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>长安旧事</dc:title>
    <dc:creator>沈墨</dc:creator>
    <dc:language>zh-CN</dc:language>
    <dc:identifier id="uid">urn:uuid:test-book-001</dc:identifier>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="cover" href="cover.html" media-type="application/xhtml+xml"/>
    <item id="toc" href="book-toc.html" media-type="application/xhtml+xml"/>
    <item id="ch1" href="chapter1.html" media-type="application/xhtml+xml"/>
    <item id="ch2" href="chapter2.html" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="cover"/>
    <itemref idref="toc"/>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
  </spine>
  <guide><reference type="toc" title="目录" href="book-toc.html"/></guide>
</package>`))
	addFile("OEBPS/toc.ncx", []byte(`<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="p1" playOrder="1"><navLabel><text>第1章 秋雨入长安</text></navLabel><content src="chapter1.html"/></navPoint>
    <navPoint id="p2" playOrder="2"><navLabel><text>第2章 曲江书肆</text></navLabel><content src="chapter2.html"/></navPoint>
  </navMap>
</ncx>`))
	addFile("OEBPS/cover.png", pngBuf.Bytes())
	addFile("OEBPS/cover.html", []byte(`<html><body><div><img src="cover.png" alt="cover"/><h1>长安旧事</h1></div></body></html>`))
	addFile("OEBPS/book-toc.html", []byte(`<html><body><h2>目录</h2><a href="chapter1.html">第1章 秋雨入长安</a><br/><a href="chapter2.html">第2章 曲江书肆</a></body></html>`))
	addFile("OEBPS/chapter1.html", []byte(`<html><body><h2>第1章 秋雨入长安</h2>`+strings.Repeat(`<p>　　深秋细雨落了整整一夜，青石板泛着微光。</p>`, 60)+`</body></html>`))
	addFile("OEBPS/chapter2.html", []byte(`<html><body><h2>第2章 曲江书肆</h2>`+strings.Repeat(`<p>　　午后雨势渐歇，云层裂开淡金缝隙。</p>`, 40)+`</body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func verifyMOBIStructure(t *testing.T, data []byte, mode int) {
	t.Helper()
	if len(data) < 256 {
		t.Fatalf("MOBI 文件过小: %d", len(data))
	}
	if string(data[60:64]) != "BOOK" || string(data[64:68]) != "MOBI" {
		t.Fatalf("PalmDB Type/Creator 异常: %q/%q", data[60:64], data[64:68])
	}
	nrecs := int(binary.BigEndian.Uint16(data[76:78]))
	offs := make([]int, nrecs+1)
	for i := 0; i < nrecs; i++ {
		offs[i] = int(binary.BigEndian.Uint32(data[78+i*8:]))
	}
	offs[nrecs] = len(data)
	recs := make([][]byte, nrecs)
	for i := 0; i < nrecs; i++ {
		recs[i] = data[offs[i]:offs[i+1]]
	}

	r0 := recs[0]
	comp := binary.BigEndian.Uint16(r0[0:2])
	textLen := binary.BigEndian.Uint32(r0[4:8])
	textRecs := int(binary.BigEndian.Uint16(r0[8:10]))
	if string(r0[16:20]) != "MOBI" {
		t.Fatalf("缺少 MOBI 头部魔数")
	}
	firstImg := binary.BigEndian.Uint32(r0[108:112])
	huffOff := binary.BigEndian.Uint32(r0[112:116])
	huffCnt := binary.BigEndian.Uint32(r0[116:120])
	indxOff := binary.BigEndian.Uint32(r0[244:248])

	// 校验压缩标记并完整还原正文 HTML
	var htmlBuf bytes.Buffer
	switch mode {
	case 0:
		if comp != mobiCompNone {
			t.Fatalf("mode=0 压缩码=%d", comp)
		}
		for i := 1; i <= textRecs; i++ {
			htmlBuf.Write(recs[i])
		}
	case 1:
		if comp != mobiCompPalmDOC {
			t.Fatalf("mode=1 压缩码=%d", comp)
		}
		for i := 1; i <= textRecs; i++ {
			dec, err := decompressPalmDOC(recs[i])
			if err != nil {
				t.Fatalf("mode=1 解压 rec[%d] 失败: %v", i, err)
			}
			htmlBuf.Write(dec)
		}
	case 2:
		if comp != mobiCompHuffDic || huffCnt < 2 {
			t.Fatalf("mode=2 压缩码=%d huffCnt=%d", comp, huffCnt)
		}
		huffRec := recs[huffOff]
		cdics := recs[huffOff+1 : huffOff+huffCnt]
		for i := 1; i <= textRecs; i++ {
			dec, err := decompressHuffDic(huffRec, cdics, recs[i])
			if err != nil {
				t.Fatalf("mode=2 解压 rec[%d] 失败: %v", i, err)
			}
			htmlBuf.Write(dec)
		}
	}

	if uint32(htmlBuf.Len()) != textLen {
		t.Fatalf("mode=%d 解压正文长度=%d, Header textLen=%d", mode, htmlBuf.Len(), textLen)
	}
	htmlStr := htmlBuf.String()
	for _, want := range []string{"第1章 秋雨入长安", "第2章 曲江书肆", `recindex="00001"`, "filepos=", "<mbp:pagebreak/>"} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("mode=%d 正文缺少关键内容 %q", mode, want)
		}
	}

	// 校验 INDX / JPEG 封面 + 缩略图 / FLIS / FCIS / EOF
	if indxOff == noRecord || string(recs[indxOff][:4]) != "INDX" {
		t.Errorf("mode=%d 缺少有效 INDX 记录: off=%d", mode, indxOff)
	}
	if firstImg == noRecord || len(recs[firstImg]) < 4 || recs[firstImg][0] != 0xFF || recs[firstImg][1] != 0xD8 {
		t.Errorf("mode=%d 封面图片未转码为有效 JPEG", mode)
	}
	if len(recs[firstImg+1]) < 4 || recs[firstImg+1][0] != 0xFF || recs[firstImg+1][1] != 0xD8 {
		t.Errorf("mode=%d 缺少封面缩略图 JPEG", mode)
	}
	if !bytes.Equal(recs[nrecs-1], []byte{0xE9, 0x8E, 0x0D, 0x0A}) {
		t.Errorf("mode=%d EOF 尾记录异常: %x", mode, recs[nrecs-1])
	}
	if string(recs[nrecs-2][:4]) != "FCIS" || string(recs[nrecs-3][:4]) != "FLIS" {
		t.Errorf("mode=%d 缺少 FLIS/FCIS 尾记录", mode)
	}
}
