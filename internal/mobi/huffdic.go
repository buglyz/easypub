package mobi

import (
	"container/heap"
	"encoding/binary"
	"sort"
	"unicode/utf8"
)

// huffDicEncoder 实现 Amazon Kindle HUFF/CDIC (-c2) 词典哈夫曼压缩。
type huffDicEncoder struct {
	huffRecord  []byte
	cdicRecords [][]byte

	// 编码查找表：短语 -> (code, bitLen)
	phraseMap map[string]huffCode
	byteCodes [256]huffCode
	maxPhrase int
}

type huffCode struct {
	code   uint32
	bitLen uint8
}

type huffSymbol struct {
	text   string
	freq   int
	bitLen int
}

// buildHuffDic 基于输入文本块统计词频，构建标准 Kindle HUFF (2584B) + CDIC 记录与编码表。
func buildHuffDic(chunks [][]byte) (*huffDicEncoder, error) {
	// 1. 统计单字节频次 + 高频中文单字/双字/常用 HTML 标签短语
	byteFreq := make([]int, 256)
	phraseFreq := make(map[string]int, 1024)

	for _, ch := range chunks {
		for _, b := range ch {
			byteFreq[b]++
		}
		collectCandidatePhrases(ch, phraseFreq)
	}

	// 选出收益最高的前 256 个多字节短语（主要为高频 3 字节汉字、6 字节中文词与常见 HTML 标签）
	type cand struct {
		text  string
		score int
		freq  int
	}
	cands := make([]cand, 0, len(phraseFreq))
	for s, f := range phraseFreq {
		if f < 4 {
			continue
		}
		score := f * (len(s) - 1)
		cands = append(cands, cand{text: s, score: score, freq: f})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].text < cands[j].text
	})
	const maxPhrases = 256
	if len(cands) > maxPhrases {
		cands = cands[:maxPhrases]
	}

	// 2. 组装完整符号集：256 个单字节（保证任意字节流 100% 可编码）+ 精选高频短语
	// 总计 256..512 个符号，最大码长严格 <= 24 位（远低于 Kindle 32-bit 限制）且全 0 码长 >= 8 位。
	symbols := make([]huffSymbol, 0, 256+len(cands))
	for b := 0; b < 256; b++ {
		f := byteFreq[b]
		if f <= 0 {
			f = 1 // 保留低频兜底，避免漏编任何字节
		}
		symbols = append(symbols, huffSymbol{text: string([]byte{byte(b)}), freq: f})
	}
	maxPhraseLen := 1
	for _, c := range cands {
		if len(c.text) > maxPhraseLen {
			maxPhraseLen = len(c.text)
		}
		symbols = append(symbols, huffSymbol{text: c.text, freq: c.freq})
	}

	// 3. 构建长度受限（<= 24 bit）的规范 Huffman 码长
	assignBoundedCodeLengths(symbols, 24)

	// 按码长升序排列，同码长按词典序稳定排序
	sort.Slice(symbols, func(i, j int) bool {
		if symbols[i].bitLen != symbols[j].bitLen {
			return symbols[i].bitLen < symbols[j].bitLen
		}
		return symbols[i].text < symbols[j].text
	})

	// 4. 逆向 Canonical 码值分配（与 kindlegen_v2.9 完全一致：从全 1 向下分配）
	var countByLen [33]int
	for _, s := range symbols {
		countByLen[s.bitLen]++
	}

	var minCodeUnshifted [33]uint32
	var baseMaxUnshifted [33]uint32

	enc := &huffDicEncoder{
		phraseMap: make(map[string]huffCode, len(symbols)),
		maxPhrase: maxPhraseLen,
	}

	prevMin := uint32(1)
	symIdx := 0
	for l := 1; l <= 32; l++ {
		cnt := countByLen[l]
		if cnt == 0 {
			prevMin <<= 1
			minCodeUnshifted[l] = prevMin
			baseMaxUnshifted[l] = 0
			continue
		}
		maxRaw := (prevMin << 1) - 1
		minRaw := maxRaw - uint32(cnt) + 1
		minCodeUnshifted[l] = minRaw
		baseMaxUnshifted[l] = maxRaw + uint32(symIdx)

		for k := 0; k < cnt; k++ {
			code := maxRaw - uint32(k)
			sym := symbols[symIdx+k]
			hc := huffCode{code: code, bitLen: uint8(l)}
			if len(sym.text) == 1 {
				enc.byteCodes[sym.text[0]] = hc
			} else {
				enc.phraseMap[sym.text] = hc
			}
		}
		prevMin = minRaw
		symIdx += cnt
	}

	// 5. 构建 2584 字节 HUFF 记录（前段 Big-Endian，后段 Little-Endian）
	var dict1 [256]uint32
	var dict2 [64]uint32
	var minShifted [33]uint32
	for l := 1; l <= 32; l++ {
		dict2[(l-1)*2] = minCodeUnshifted[l]
		dict2[(l-1)*2+1] = baseMaxUnshifted[l]
		if l < 32 {
			minShifted[l] = minCodeUnshifted[l] << (32 - l)
		} else {
			minShifted[l] = minCodeUnshifted[l]
		}
	}

	for b := 0; b < 256; b++ {
		prefixLo := uint32(b) << 24
		matchedShort := false
		for l := 1; l <= 8; l++ {
			if countByLen[l] > 0 && prefixLo >= minShifted[l] {
				dict1[b] = (baseMaxUnshifted[l] << 8) | 0x80 | uint32(l)
				matchedShort = true
				break
			}
		}
		if !matchedShort {
			// 码长 > 8：取最小可能码长（通常为 9）
			firstLong := 9
			for firstLong <= 32 && countByLen[firstLong] == 0 {
				firstLong++
			}
			dict1[b] = uint32(firstLong)
		}
	}

	huffRec := make([]byte, 2584)
	copy(huffRec[0:4], "HUFF")
	binary.BigEndian.PutUint32(huffRec[4:8], 24)
	binary.BigEndian.PutUint32(huffRec[8:12], 24)
	binary.BigEndian.PutUint32(huffRec[12:16], 1048)
	binary.BigEndian.PutUint32(huffRec[16:20], 1304)
	binary.BigEndian.PutUint32(huffRec[20:24], 2328)
	for i := 0; i < 256; i++ {
		binary.BigEndian.PutUint32(huffRec[24+i*4:], dict1[i])
		binary.LittleEndian.PutUint32(huffRec[1304+i*4:], dict1[i])
	}
	for i := 0; i < 64; i++ {
		binary.BigEndian.PutUint32(huffRec[1048+i*4:], dict2[i])
		binary.LittleEndian.PutUint32(huffRec[2328+i*4:], dict2[i])
	}
	enc.huffRecord = huffRec

	// 6. 构建 CDIC 记录（codeBits=7，每条 CDIC 最多 128 个终结词条，flag=0x8000）
	const codeBits = 7
	const pageSize = 1 << codeBits
	totalPhrases := len(symbols)
	for start := 0; start < totalPhrases; start += pageSize {
		end := start + pageSize
		if end > totalPhrases {
			end = totalPhrases
		}
		cnt := end - start
		tableBytes := cnt * 2
		dataLen := 0
		for i := start; i < end; i++ {
			dataLen += 2 + len(symbols[i].text)
		}
		rec := make([]byte, 16+tableBytes+dataLen)
		copy(rec[0:4], "CDIC")
		binary.BigEndian.PutUint32(rec[4:8], 16)
		binary.BigEndian.PutUint32(rec[8:12], uint32(totalPhrases))
		binary.BigEndian.PutUint32(rec[12:16], codeBits)

		cur := tableBytes
		for i := 0; i < cnt; i++ {
			s := symbols[start+i].text
			binary.BigEndian.PutUint16(rec[16+i*2:], uint16(cur))
			binary.BigEndian.PutUint16(rec[16+cur:], uint16(0x8000|len(s)))
			copy(rec[16+cur+2:], s)
			cur += 2 + len(s)
		}
		enc.cdicRecords = append(enc.cdicRecords, rec)
	}

	return enc, nil
}

// compressChunk 使用已构建的 HUFF/CDIC 码表压缩单个文本块。
func (e *huffDicEncoder) compressChunk(src []byte) []byte {
	out := make([]byte, 0, len(src))
	var bitBuf uint64
	var bitCnt uint8

	emit := func(hc huffCode) {
		bitBuf = (bitBuf << hc.bitLen) | uint64(hc.code)
		bitCnt += hc.bitLen
		for bitCnt >= 8 {
			bitCnt -= 8
			out = append(out, byte(bitBuf>>bitCnt))
		}
	}

	n := len(src)
	for i := 0; i < n; {
		matched := false
		maxL := e.maxPhrase
		if n-i < maxL {
			maxL = n - i
		}
		for l := maxL; l >= 2; l-- {
			if hc, ok := e.phraseMap[string(src[i:i+l])]; ok {
				emit(hc)
				i += l
				matched = true
				break
			}
		}
		if !matched {
			emit(e.byteCodes[src[i]])
			i++
		}
	}
	if bitCnt > 0 {
		out = append(out, byte(bitBuf<<(8-bitCnt)))
	}
	return out
}

func collectCandidatePhrases(ch []byte, freq map[string]int) {
	// 1. 常见 HTML 标签片段
	commonTags := []string{"<p>", "</p>", "<br/>", "<div>", "</div>", "　　"}
	for _, t := range commonTags {
		tb := []byte(t)
		for i := 0; i+len(tb) <= len(ch); i++ {
			if string(ch[i:i+len(tb)]) == t {
				freq[t]++
				i += len(tb) - 1
			}
		}
	}
	// 2. 高频 UTF-8 多字节字符（如常用汉字，每个 3 字节）
	for i := 0; i < len(ch); {
		if ch[i] < 0x80 {
			i++
			continue
		}
		_, sz := utf8.DecodeRune(ch[i:])
		if sz >= 2 && i+sz <= len(ch) {
			freq[string(ch[i:i+sz])]++
			i += sz
		} else {
			i++
		}
	}
}

type huffNode struct {
	freq  int
	sym   int
	left  *huffNode
	right *huffNode
}

type huffHeap []*huffNode

func (h huffHeap) Len() int           { return len(h) }
func (h huffHeap) Less(i, j int) bool { return h[i].freq < h[j].freq }
func (h huffHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *huffHeap) Push(x any)        { *h = append(*h, x.(*huffNode)) }
func (h *huffHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// assignBoundedCodeLengths 构建 Huffman 树并确保最大码长不超过 maxBits（Kraft 不等式严格平衡）。
func assignBoundedCodeLengths(symbols []huffSymbol, maxBits int) {
	h := make(huffHeap, len(symbols))
	for i, s := range symbols {
		h[i] = &huffNode{freq: s.freq, sym: i}
	}
	heap.Init(&h)
	for h.Len() > 1 {
		a := heap.Pop(&h).(*huffNode)
		b := heap.Pop(&h).(*huffNode)
		heap.Push(&h, &huffNode{freq: a.freq + b.freq, sym: -1, left: a, right: b})
	}
	var walk func(n *huffNode, depth int)
	walk = func(n *huffNode, depth int) {
		if n.sym >= 0 {
			if depth == 0 {
				depth = 1
			}
			symbols[n.sym].bitLen = depth
			return
		}
		walk(n.left, depth+1)
		walk(n.right, depth+1)
	}
	walk(h[0], 0)

	// 若出现超过 maxBits 的极端长尾，采用标准 Kraft 重平衡压回 maxBits 以内
	exceed := false
	for _, s := range symbols {
		if s.bitLen > maxBits {
			exceed = true
			break
		}
	}
	if !exceed {
		return
	}

	// 按原始深度降序排列便于调整
	order := make([]int, len(symbols))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return symbols[order[i]].bitLen > symbols[order[j]].bitLen
	})

	kraftLimit := uint64(1) << maxBits
	var kraft uint64
	for _, idx := range order {
		if symbols[idx].bitLen > maxBits {
			symbols[idx].bitLen = maxBits
		}
		kraft += uint64(1) << (maxBits - symbols[idx].bitLen)
	}
	for kraft > kraftLimit {
		for i := len(order) - 1; i >= 0 && kraft > kraftLimit; i-- {
			idx := order[i]
			if symbols[idx].bitLen < maxBits {
				kraft -= uint64(1) << (maxBits - symbols[idx].bitLen)
				symbols[idx].bitLen++
				kraft += uint64(1) << (maxBits - symbols[idx].bitLen)
			}
		}
	}
	for kraft < kraftLimit {
		for _, idx := range order {
			if symbols[idx].bitLen > 1 {
				add := uint64(1) << (maxBits - symbols[idx].bitLen)
				if kraft+add <= kraftLimit {
					symbols[idx].bitLen--
					kraft += add
				}
			}
		}
	}
}
