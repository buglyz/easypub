package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// encodeVWIForward 编码 Kindle 前向变长整数（VWI）：
// 每字节承载 7 位有效数据，最高位 bit7=1 表示最后一个字节（与 sample_c0.mobi CNCX/INDX 字节实测一致）。
func encodeVWIForward(val uint32) []byte {
	var tmp [5]byte
	n := 0
	for {
		tmp[n] = byte(val & 0x7F)
		val >>= 7
		n++
		if val == 0 {
			break
		}
	}
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = tmp[n-1-i]
	}
	out[n-1] |= 0x80
	return out
}

// buildNCXIndex 构建标准 MOBI NCX 目录索引记录序列：[INDX 0 (头), INDX 1..K (条目页), CNCX 1..M (标题池)]。
// 返回记录列表和 CNCX 记录数；若 entries 为空返回 nil。
func buildNCXIndex(entries []ncxIndexEntry) ([][]byte, int) {
	if len(entries) == 0 {
		return nil, 0
	}

	// 1. 构建 CNCX 标题池（单条记录上限 65500 字节）
	const maxCNCXSize = 65500
	var cncxRecs [][]byte
	var curCNCX bytes.Buffer
	labelOffsets := make([]uint32, len(entries))

	for i, e := range entries {
		lbl := []byte(e.Label)
		if len(lbl) > 512 {
			lbl = lbl[:512]
		}
		itemLen := len(encodeVWIForward(uint32(len(lbl)))) + len(lbl)
		if curCNCX.Len() > 0 && curCNCX.Len()+itemLen > maxCNCXSize {
			cncxRecs = append(cncxRecs, append([]byte(nil), curCNCX.Bytes()...))
			curCNCX.Reset()
		}
		// Kindle CNCX 偏移：全局累加偏移（每页按 0x10000 步进，单页时即页内偏移）
		pageIdx := len(cncxRecs)
		labelOffsets[i] = uint32(pageIdx*0x10000 + curCNCX.Len())
		curCNCX.Write(encodeVWIForward(uint32(len(lbl))))
		curCNCX.Write(lbl)
	}
	if curCNCX.Len() > 0 {
		cncxRecs = append(cncxRecs, append([]byte(nil), curCNCX.Bytes()...))
	}

	// 2. 构建 INDX 数据页（每页最多 ~400 条，控制在 ~16KB 以内）
	const maxEntriesPerPage = 400
	type dataPage struct {
		rec     []byte
		lastKey string
		count   int
	}
	var pages []dataPage

	for start := 0; start < len(entries); start += maxEntriesPerPage {
		end := start + maxEntriesPerPage
		if end > len(entries) {
			end = len(entries)
		}
		var body bytes.Buffer
		offsets := make([]uint16, 0, end-start)
		lastKey := ""

		for i := start; i < end; i++ {
			e := entries[i]
			key := fmt.Sprintf("%04x", i)
			lastKey = key
			offsets = append(offsets, uint16(192+body.Len()))

			body.WriteByte(byte(len(key)))
			body.WriteString(key)
			// control byte 0x0F：对应 TAGX 4 个 tag（bit0=offset, bit1=length, bit2=label, bit3=depth）
			body.WriteByte(0x0F)
			body.Write(encodeVWIForward(uint32(e.Offset)))
			body.Write(encodeVWIForward(uint32(e.Length)))
			body.Write(encodeVWIForward(labelOffsets[i]))
			body.Write(encodeVWIForward(uint32(e.Depth)))
		}

		// 4 字节对齐
		for body.Len()%4 != 0 {
			body.WriteByte(0)
		}

		idxtOff := 192 + body.Len()
		var idxt bytes.Buffer
		idxt.WriteString("IDXT")
		for _, o := range offsets {
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], o)
			idxt.Write(b[:])
		}
		for idxt.Len()%4 != 0 {
			idxt.WriteByte(0)
		}

		rec := make([]byte, 192+body.Len()+idxt.Len())
		copy(rec[0:4], "INDX")
		binary.BigEndian.PutUint32(rec[4:8], 192)              // header_len
		binary.BigEndian.PutUint32(rec[8:12], 0)               // index_type
		binary.BigEndian.PutUint32(rec[12:16], 1)              // idxt_encoding / type=1 (data page)
		binary.BigEndian.PutUint32(rec[16:20], 0)              // unknown
		binary.BigEndian.PutUint32(rec[20:24], uint32(idxtOff))
		binary.BigEndian.PutUint32(rec[24:28], uint32(end-start))
		binary.BigEndian.PutUint32(rec[28:32], 0xFFFFFFFF)
		binary.BigEndian.PutUint32(rec[32:36], 0xFFFFFFFF)
		copy(rec[192:], body.Bytes())
		copy(rec[idxtOff:], idxt.Bytes())

		pages = append(pages, dataPage{
			rec:     rec,
			lastKey: lastKey,
			count:   end - start,
		})
	}

	// 3. 构建 INDX 0 主头记录（192B header + 32B TAGX + meta entries + IDXT）
	// TAGX 定义与 sample_c0.mobi rec[3] 字节级一致：
	//   tag=1 (offset,  1 val, mask 0x01)
	//   tag=2 (length,  1 val, mask 0x02)
	//   tag=3 (label,   1 val, mask 0x04)
	//   tag=4 (depth,   1 val, mask 0x08)
	//   end marker: 00 00 00 01
	tagx := []byte{
		'T', 'A', 'G', 'X',
		0x00, 0x00, 0x00, 0x20, // len = 32
		0x00, 0x00, 0x00, 0x01, // control byte count = 1
		0x01, 0x01, 0x01, 0x00, // tag 1: offset
		0x02, 0x01, 0x02, 0x00, // tag 2: length
		0x03, 0x01, 0x04, 0x00, // tag 3: label
		0x04, 0x01, 0x08, 0x00, // tag 4: depth
		0x00, 0x00, 0x00, 0x01, // end of control group
	}

	var metaBody bytes.Buffer
	metaOffsets := make([]uint16, 0, len(pages))
	for _, p := range pages {
		metaOffsets = append(metaOffsets, uint16(192+len(tagx)+metaBody.Len()))
		metaBody.WriteByte(byte(len(p.lastKey)))
		metaBody.WriteString(p.lastKey)
		var cntB [2]byte
		binary.BigEndian.PutUint16(cntB[:], uint16(p.count))
		metaBody.Write(cntB[:])
	}
	for metaBody.Len()%4 != 0 {
		metaBody.WriteByte(0)
	}

	idxtOff := 192 + len(tagx) + metaBody.Len()
	var metaIDXT bytes.Buffer
	metaIDXT.WriteString("IDXT")
	for _, o := range metaOffsets {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], o)
		metaIDXT.Write(b[:])
	}
	for metaIDXT.Len()%4 != 0 {
		metaIDXT.WriteByte(0)
	}

	headRec := make([]byte, idxtOff+metaIDXT.Len())
	copy(headRec[0:4], "INDX")
	binary.BigEndian.PutUint32(headRec[4:8], 192)
	binary.BigEndian.PutUint32(headRec[8:12], 0)
	binary.BigEndian.PutUint32(headRec[12:16], 0)
	binary.BigEndian.PutUint32(headRec[16:20], 2) // index_type = 2 (inflection / NCX)
	binary.BigEndian.PutUint32(headRec[20:24], uint32(idxtOff))
	binary.BigEndian.PutUint32(headRec[24:28], uint32(len(pages)))
	binary.BigEndian.PutUint32(headRec[28:32], 65001) // UTF-8
	binary.BigEndian.PutUint32(headRec[32:36], 0xFFFFFFFF)
	binary.BigEndian.PutUint32(headRec[36:40], uint32(len(entries))) // total entries
	binary.BigEndian.PutUint32(headRec[52:56], uint32(len(cncxRecs)))
	binary.BigEndian.PutUint32(headRec[180:184], 192) // TAGX offset

	copy(headRec[192:], tagx)
	copy(headRec[192+len(tagx):], metaBody.Bytes())
	copy(headRec[idxtOff:], metaIDXT.Bytes())

	all := make([][]byte, 0, 1+len(pages)+len(cncxRecs))
	all = append(all, headRec)
	for _, p := range pages {
		all = append(all, p.rec)
	}
	all = append(all, cncxRecs...)
	return all, len(cncxRecs)
}
