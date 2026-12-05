package mobi

import (
	"fmt"
	"unicode/utf8"
)

const palmDOCRecordSize = 4096

// splitUTF8Chunks 将 UTF-8 字节流按不超过 maxChunk 字节分块，并保证每块边界不劈开多字节 UTF-8 字符。
func splitUTF8Chunks(data []byte, maxChunk int) [][]byte {
	if maxChunk <= 0 {
		maxChunk = palmDOCRecordSize
	}
	if len(data) == 0 {
		return [][]byte{[]byte{}}
	}
	chunks := make([][]byte, 0, (len(data)+maxChunk-1)/maxChunk)
	for pos := 0; pos < len(data); {
		end := pos + maxChunk
		if end >= len(data) {
			chunks = append(chunks, data[pos:])
			break
		}
		// 若 end 恰好落在 UTF-8 续字节（10xxxxxx）上，向前退到字符起点（最多退 3 字节）
		if end > pos && (data[end]&0xC0) == 0x80 {
			back := end - 1
			for back > pos && (data[back]&0xC0) == 0x80 && end-back < utf8.UTFMax {
				back--
			}
			if back > pos {
				end = back
			}
		}
		chunks = append(chunks, data[pos:end])
		pos = end
	}
	return chunks
}

// compressPalmDOC 使用标准 PalmDOC LZ77 算法（对应 kindlegen -c1）压缩单个分块。
func compressPalmDOC(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	out := make([]byte, 0, len(src))
	n := len(src)

	for i := 0; i < n; {
		// 1. 尝试在过去 2047 字节窗口内查找 3..10 字节最长回溯匹配
		bestLen := 0
		bestDist := 0
		if i+3 <= n {
			winStart := i - 2047
			if winStart < 0 {
				winStart = 0
			}
			maxMatch := 10
			if n-i < maxMatch {
				maxMatch = n - i
			}
			b0, b1, b2 := src[i], src[i+1], src[i+2]
			for j := i - 1; j >= winStart; j-- {
				if src[j] != b0 || src[j+1] != b1 || src[j+2] != b2 {
					continue
				}
				l := 3
				for l < maxMatch && src[j+l] == src[i+l] {
					l++
				}
				if l > bestLen {
					bestLen = l
					bestDist = i - j
					if bestLen == maxMatch {
						break
					}
				}
			}
		}

		if bestLen >= 3 {
			// PalmDOC 2-byte length-distance pair:
			// bit15=1, bit14=0, bits 13..3 = distance (1..2047), bits 2..0 = length-3 (0..7)
			pair := uint16(0x8000) | uint16(bestDist<<3) | uint16(bestLen-3)
			out = append(out, byte(pair>>8), byte(pair))
			i += bestLen
			continue
		}

		b := src[i]
		// 2. 空格 + 0x40..0x7F 的 ASCII 字符可压成单字节 (c ^ 0x80)
		if b == ' ' && i+1 < n && src[i+1] >= 0x40 && src[i+1] <= 0x7F {
			out = append(out, src[i+1]^0x80)
			i += 2
			continue
		}

		// 3. 普通单字节字面量：0x00 或 0x09..0x7F
		if b == 0x00 || (b >= 0x09 && b <= 0x7F) {
			out = append(out, b)
			i++
			continue
		}

		// 4. 其余字节（0x01..0x08 或 >=0x80，如 UTF-8 中文）打包为 0x01..0x08 字面量序列
		runStart := i
		for i < n && i-runStart < 8 {
			c := src[i]
			if c == 0x00 || (c >= 0x09 && c <= 0x7F) {
				break
			}
			i++
		}
		runLen := i - runStart
		out = append(out, byte(runLen))
		out = append(out, src[runStart:i]...)
	}

	return out
}

// decompressPalmDOC 解压 PalmDOC LZ77 字节流（用于往返校验与测试）。
func decompressPalmDOC(src []byte) ([]byte, error) {
	out := make([]byte, 0, len(src)*2)
	for i := 0; i < len(src); {
		c := src[i]
		i++
		switch {
		case c == 0x00 || (c >= 0x09 && c <= 0x7F):
			out = append(out, c)
		case c >= 0x01 && c <= 0x08:
			n := int(c)
			if i+n > len(src) {
				return nil, fmt.Errorf("PalmDOC 字面量序列越界: need %d, left %d", n, len(src)-i)
			}
			out = append(out, src[i:i+n]...)
			i += n
		case c >= 0x80 && c <= 0xBF:
			if i >= len(src) {
				return nil, fmt.Errorf("PalmDOC 回溯对截断")
			}
			b1 := src[i]
			i++
			v := (uint16(c)<<8 | uint16(b1)) & 0x3FFF
			dist := int(v >> 3)
			length := int(v&7) + 3
			if dist == 0 || dist > len(out) {
				return nil, fmt.Errorf("PalmDOC 回溯距离非法: dist=%d out=%d", dist, len(out))
			}
			for k := 0; k < length; k++ {
				out = append(out, out[len(out)-dist])
			}
		default: // 0xC0..0xFF
			out = append(out, ' ', c^0x80)
		}
	}
	return out, nil
}
