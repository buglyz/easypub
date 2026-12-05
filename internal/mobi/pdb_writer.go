package mobi

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"strings"
	"time"
)

const (
	mobiCompNone    uint16 = 1
	mobiCompPalmDOC uint16 = 2
	mobiCompHuffDic uint16 = 17480

	noRecord uint32 = 0xFFFFFFFF
)

type exthEntry struct {
	Type uint32
	Data []byte
}

// buildMOBIFile 将解析好的 epubBook 与扁平化内容打包为标准 MOBI6 文件并原子落盘。
func buildMOBIFile(book *epubBook, flat *flattenedBook, compress int, outPath string) error {
	// 1. 按 4096 字节对齐 UTF-8 字符边界切分 HTML 正文
	rawChunks := splitUTF8Chunks(flat.HTML, palmDOCRecordSize)
	textLen := uint32(len(flat.HTML))

	var compType uint16
	var textRecords [][]byte
	var huffRecords [][]byte

	switch compress {
	case 0:
		compType = mobiCompNone
		textRecords = rawChunks
	case 2:
		enc, err := buildHuffDic(rawChunks)
		if err != nil {
			return fmt.Errorf("构建 HUFF/CDIC 词典失败: %w", err)
		}
		compType = mobiCompHuffDic
		textRecords = make([][]byte, len(rawChunks))
		for i, ch := range rawChunks {
			textRecords[i] = enc.compressChunk(ch)
		}
		huffRecords = make([][]byte, 0, 1+len(enc.cdicRecords))
		huffRecords = append(huffRecords, enc.huffRecord)
		huffRecords = append(huffRecords, enc.cdicRecords...)
	default: // 默认 -c1: PalmDOC LZ77
		compType = mobiCompPalmDOC
		textRecords = make([][]byte, len(rawChunks))
		for i, ch := range rawChunks {
			textRecords[i] = compressPalmDOC(ch)
		}
	}

	// 2. 准备图片记录（规范化转码为 JPEG；若有封面图则顺带生成缩略图）
	var imgRecords [][]byte
	hasCover := false
	hasThumb := false
	for idx, raw := range flat.Images {
		jpg, imgObj := normalizeImageToJPEG(raw)
		if len(jpg) == 0 {
			continue
		}
		imgRecords = append(imgRecords, jpg)
		if idx == 0 && flat.HasCoverImg {
			hasCover = true
			if imgObj != nil {
				if thumb := buildThumbnailJPEG(imgObj, 180, 240); len(thumb) > 0 {
					imgRecords = append(imgRecords, thumb)
					hasThumb = true
				}
			}
		}
	}

	// 3. 构建 NCX INDX 目录记录
	indxRecords, _ := buildNCXIndex(flat.NCXEntries)

	// 4. 计算所有非文本记录在 PalmDB 中的精确索引位置
	// 布局：
	//   [0]               Record 0 (PalmDOC + MOBI + EXTH + FullName)
	//   [1 .. N]          Text records
	//   [N+1 .. ]         HUFF + CDIC records (仅 -c2)
	//   [...]             INDX 0 + INDX data + CNCX (若有)
	//   [...]             Image records (若有，封面占首个、缩略图占第二个)
	//   [...]             FLIS (36B)
	//   [...]             FCIS (52B)
	//   [...]             EOF  (4B: E9 8E 0D 0A)
	nextIdx := uint32(1 + len(textRecords))
	firstNonBookIdx := nextIdx

	huffOffset := uint32(0)
	huffCount := uint32(0)
	if len(huffRecords) > 0 {
		huffOffset = nextIdx
		huffCount = uint32(len(huffRecords))
		nextIdx += huffCount
	}

	indxOffset := noRecord
	if len(indxRecords) > 0 {
		indxOffset = nextIdx
		nextIdx += uint32(len(indxRecords))
	}

	firstImgIdx := noRecord
	if len(imgRecords) > 0 {
		firstImgIdx = nextIdx
		nextIdx += uint32(len(imgRecords))
	}

	flisIdx := nextIdx
	nextIdx++
	fcisIdx := nextIdx
	nextIdx++

	// 5. 构建 EXTH 元数据记录
	exthEntries := make([]exthEntry, 0, 12)
	if book.Author != "" {
		exthEntries = append(exthEntries, exthEntry{Type: 100, Data: []byte(book.Author)})
	}
	if book.Publisher != "" {
		exthEntries = append(exthEntries, exthEntry{Type: 101, Data: []byte(book.Publisher)})
	}
	if book.Description != "" {
		exthEntries = append(exthEntries, exthEntry{Type: 103, Data: []byte(book.Description)})
	}
	pubDate := book.Date
	if pubDate == "" {
		pubDate = time.Now().UTC().Format("2006-01-02")
	}
	exthEntries = append(exthEntries, exthEntry{Type: 106, Data: []byte(pubDate)})
	exthEntries = append(exthEntries, exthEntry{Type: 109, Data: []byte("Created with easypub-mygo")})
	if flat.TextOffset > 0 {
		exthEntries = append(exthEntries, exthEntry{Type: 116, Data: u32Bytes(uint32(flat.TextOffset))})
	}
	if hasCover {
		exthEntries = append(exthEntries, exthEntry{Type: 201, Data: u32Bytes(0)})
		if hasThumb {
			exthEntries = append(exthEntries, exthEntry{Type: 202, Data: u32Bytes(1)})
		}
		exthEntries = append(exthEntries, exthEntry{Type: 203, Data: u32Bytes(0)})
	}
	// Creator metadata（与 kindlegen 习惯对齐）
	exthEntries = append(exthEntries,
		exthEntry{Type: 204, Data: u32Bytes(200)},
		exthEntry{Type: 205, Data: u32Bytes(2)},
		exthEntry{Type: 206, Data: u32Bytes(9)},
		exthEntry{Type: 207, Data: u32Bytes(0)},
		exthEntry{Type: 503, Data: []byte(book.Title)},
		exthEntry{Type: 524, Data: []byte(book.Language)},
	)
	exthBlock := encodeEXTH(exthEntries)

	// 6. 构建 Record 0 (16B PalmDOC + 248B MOBI Header + EXTH + FullName)
	const mobiHdrLen = 248
	fullNameBytes := []byte(book.Title)
	fullNameOff := uint32(16 + mobiHdrLen + len(exthBlock))

	rec0Len := int(fullNameOff) + len(fullNameBytes) + 2
	for rec0Len%4 != 0 {
		rec0Len++
	}
	rec0 := make([]byte, rec0Len)

	// PalmDOC Header (0..16)
	binary.BigEndian.PutUint16(rec0[0:2], compType)
	binary.BigEndian.PutUint16(rec0[2:4], 0)
	binary.BigEndian.PutUint32(rec0[4:8], textLen)
	binary.BigEndian.PutUint16(rec0[8:10], uint16(len(textRecords)))
	binary.BigEndian.PutUint16(rec0[10:12], palmDOCRecordSize)
	binary.BigEndian.PutUint16(rec0[12:14], 0) // encryption = none
	binary.BigEndian.PutUint16(rec0[14:16], 0)

	// MOBI Header (16..264)
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], mobiHdrLen)
	binary.BigEndian.PutUint32(rec0[24:28], 2)     // Mobipocket Book
	binary.BigEndian.PutUint32(rec0[28:32], 65001) // UTF-8
	binary.BigEndian.PutUint32(rec0[32:36], uniqueID(book.Title, book.Identifier))
	binary.BigEndian.PutUint32(rec0[36:40], 6) // File version 6
	for off := 40; off < 80; off += 4 {
		binary.BigEndian.PutUint32(rec0[off:off+4], noRecord)
	}
	binary.BigEndian.PutUint32(rec0[80:84], firstNonBookIdx)
	binary.BigEndian.PutUint32(rec0[84:88], fullNameOff)
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(fullNameBytes)))
	binary.BigEndian.PutUint32(rec0[92:96], mobiLocaleCode(book.Language))
	binary.BigEndian.PutUint32(rec0[96:100], 0)  // input language
	binary.BigEndian.PutUint32(rec0[100:104], 0) // output language
	binary.BigEndian.PutUint32(rec0[104:108], 6) // min version
	binary.BigEndian.PutUint32(rec0[108:112], firstImgIdx)
	binary.BigEndian.PutUint32(rec0[112:116], huffOffset)
	binary.BigEndian.PutUint32(rec0[116:120], huffCount)
	binary.BigEndian.PutUint32(rec0[120:124], 0)    // huff table offset
	binary.BigEndian.PutUint32(rec0[124:128], 0)    // huff table count
	binary.BigEndian.PutUint32(rec0[128:132], 0x50) // EXTH flags: bit 6 (0x40) EXTH present | bit 4 (0x10)
	// DRM fields = 0xFFFFFFFF (no DRM)
	binary.BigEndian.PutUint32(rec0[168:172], noRecord)
	binary.BigEndian.PutUint32(rec0[172:176], noRecord)
	binary.BigEndian.PutUint32(rec0[176:180], 0)
	binary.BigEndian.PutUint32(rec0[180:184], 0)
	// First/last content record numbers (1-based)
	binary.BigEndian.PutUint16(rec0[192:194], 1)
	binary.BigEndian.PutUint16(rec0[194:196], uint16(len(textRecords)))
	binary.BigEndian.PutUint32(rec0[196:200], 1)
	binary.BigEndian.PutUint32(rec0[200:204], fcisIdx)
	binary.BigEndian.PutUint32(rec0[204:208], 1)
	binary.BigEndian.PutUint32(rec0[208:212], flisIdx)
	binary.BigEndian.PutUint32(rec0[212:216], 1)
	binary.BigEndian.PutUint32(rec0[224:228], noRecord)
	binary.BigEndian.PutUint32(rec0[228:232], 0)
	binary.BigEndian.PutUint32(rec0[232:236], noRecord)
	binary.BigEndian.PutUint32(rec0[236:240], noRecord)
	// Extra record data flags = 0 (UTF-8 已按字符边界分块，无 trailing 字节)
	binary.BigEndian.PutUint32(rec0[240:244], 0)
	binary.BigEndian.PutUint32(rec0[244:248], indxOffset)
	binary.BigEndian.PutUint32(rec0[248:252], noRecord)
	binary.BigEndian.PutUint32(rec0[252:256], noRecord)
	binary.BigEndian.PutUint32(rec0[256:260], noRecord)
	binary.BigEndian.PutUint32(rec0[260:264], noRecord)

	copy(rec0[16+mobiHdrLen:], exthBlock)
	copy(rec0[fullNameOff:], fullNameBytes)

	// 7. 组装全部 PalmDB 记录
	allRecords := make([][]byte, 0, int(nextIdx)+1)
	allRecords = append(allRecords, rec0)
	allRecords = append(allRecords, textRecords...)
	allRecords = append(allRecords, huffRecords...)
	allRecords = append(allRecords, indxRecords...)
	allRecords = append(allRecords, imgRecords...)
	allRecords = append(allRecords, buildFLISRecord())
	allRecords = append(allRecords, buildFCISRecord(textLen))
	allRecords = append(allRecords, []byte{0xE9, 0x8E, 0x0D, 0x0A}) // EOF

	pdbBytes := encodePalmDB(sanitizePDBName(book.Title), allRecords)
	return writeFileAtomic(outPath, pdbBytes)
}

func encodeEXTH(entries []exthEntry) []byte {
	bodyLen := 0
	for _, e := range entries {
		bodyLen += 8 + len(e.Data)
	}
	total := 12 + bodyLen
	pad := (4 - (total % 4)) % 4
	out := make([]byte, total+pad)
	copy(out[0:4], "EXTH")
	binary.BigEndian.PutUint32(out[4:8], uint32(total+pad))
	binary.BigEndian.PutUint32(out[8:12], uint32(len(entries)))
	pos := 12
	for _, e := range entries {
		recLen := uint32(8 + len(e.Data))
		binary.BigEndian.PutUint32(out[pos:pos+4], e.Type)
		binary.BigEndian.PutUint32(out[pos+4:pos+8], recLen)
		copy(out[pos+8:], e.Data)
		pos += int(recLen)
	}
	return out
}

func buildFLISRecord() []byte {
	rec := make([]byte, 36)
	copy(rec[0:4], "FLIS")
	binary.BigEndian.PutUint32(rec[4:8], 8)
	binary.BigEndian.PutUint16(rec[8:10], 65)
	binary.BigEndian.PutUint32(rec[16:20], 0xFFFFFFFF)
	binary.BigEndian.PutUint16(rec[20:22], 1)
	binary.BigEndian.PutUint16(rec[22:24], 3)
	binary.BigEndian.PutUint32(rec[24:28], 3)
	binary.BigEndian.PutUint32(rec[28:32], 1)
	binary.BigEndian.PutUint32(rec[32:36], 0xFFFFFFFF)
	return rec
}

func buildFCISRecord(textLen uint32) []byte {
	rec := make([]byte, 52)
	copy(rec[0:4], "FCIS")
	binary.BigEndian.PutUint32(rec[4:8], 20)
	binary.BigEndian.PutUint32(rec[8:12], 16)
	binary.BigEndian.PutUint32(rec[12:16], 2)
	binary.BigEndian.PutUint32(rec[20:24], textLen)
	binary.BigEndian.PutUint32(rec[28:32], 40)
	binary.BigEndian.PutUint32(rec[36:40], 40)
	binary.BigEndian.PutUint32(rec[40:44], 8)
	binary.BigEndian.PutUint16(rec[44:46], 1)
	binary.BigEndian.PutUint16(rec[46:48], 1)
	return rec
}

func encodePalmDB(name string, records [][]byte) []byte {
	now := uint32(time.Now().Unix())
	hdrSize := 78 + len(records)*8 + 2
	totalSize := hdrSize
	for _, r := range records {
		totalSize += len(r)
	}

	out := make([]byte, totalSize)
	copy(out[0:31], name)
	binary.BigEndian.PutUint16(out[32:34], 0) // attributes
	binary.BigEndian.PutUint16(out[34:36], 0) // version
	binary.BigEndian.PutUint32(out[36:40], now)
	binary.BigEndian.PutUint32(out[40:44], now)
	copy(out[60:64], "BOOK")
	copy(out[64:68], "MOBI")
	binary.BigEndian.PutUint32(out[68:72], uint32(len(records)*2))
	binary.BigEndian.PutUint16(out[76:78], uint16(len(records)))

	curOff := hdrSize
	for i, r := range records {
		entry := 78 + i*8
		binary.BigEndian.PutUint32(out[entry:entry+4], uint32(curOff))
		out[entry+4] = 0
		uid := uint32(i * 2)
		out[entry+5] = byte(uid >> 16)
		out[entry+6] = byte(uid >> 8)
		out[entry+7] = byte(uid)
		copy(out[curOff:], r)
		curOff += len(r)
	}
	return out
}

func sanitizePDBName(title string) string {
	var sb strings.Builder
	for _, r := range title {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			sb.WriteRune(r)
		} else if r == ' ' {
			sb.WriteByte('_')
		}
		if sb.Len() >= 28 {
			break
		}
	}
	if sb.Len() == 0 {
		return "EasyPub_Book"
	}
	return sb.String()
}

func mobiLocaleCode(lang string) uint32 {
	low := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(low, "zh-tw"), strings.HasPrefix(low, "zh-hk"):
		return 0x0404
	case strings.HasPrefix(low, "zh"):
		return 0x0804
	case strings.HasPrefix(low, "ja"):
		return 0x0411
	default:
		return 0x0409 // en-US
	}
}

func uniqueID(title, id string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(title))
	_, _ = h.Write([]byte(id))
	return h.Sum32()
}

func u32Bytes(v uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return b[:]
}
