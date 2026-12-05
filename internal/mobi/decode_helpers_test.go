package mobi

import (
	"encoding/binary"
	"fmt"
)

// decompressPalmDOC 解压 PalmDOC LZ77 字节流（仅供往返单元测试校验）。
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
		default:
			out = append(out, ' ', c^0x80)
		}
	}
	return out, nil
}

// decompressHuffDic 标准 Kindle HUFF/CDIC 解码器（仅供往返单元测试校验）。
func decompressHuffDic(huff []byte, cdics [][]byte, src []byte) ([]byte, error) {
	if len(huff) < 1304 || string(huff[:4]) != "HUFF" {
		return nil, fmt.Errorf("无效的 HUFF 记录")
	}
	off1 := binary.BigEndian.Uint32(huff[8:12])
	off2 := binary.BigEndian.Uint32(huff[12:16])
	if int(off1)+1024 > len(huff) || int(off2)+256 > len(huff) {
		return nil, fmt.Errorf("HUFF 偏移越界")
	}

	var dict1 [256]uint32
	for i := 0; i < 256; i++ {
		dict1[i] = binary.BigEndian.Uint32(huff[int(off1)+i*4:])
	}
	var mincode [33]uint32
	var maxcode [33]uint32
	for l := 1; l <= 32; l++ {
		mn := binary.BigEndian.Uint32(huff[int(off2)+(l-1)*8:])
		mx := binary.BigEndian.Uint32(huff[int(off2)+(l-1)*8+4:])
		if l < 32 {
			mincode[l] = mn << (32 - l)
			maxcode[l] = ((mx + 1) << (32 - l)) - 1
		} else {
			mincode[l] = mn
			maxcode[l] = mx
		}
	}

	type cdicPhrase struct {
		term bool
		data []byte
	}
	var phrases []cdicPhrase
	for _, c := range cdics {
		if len(c) < 16 || string(c[:4]) != "CDIC" {
			return nil, fmt.Errorf("无效的 CDIC 记录")
		}
		nph := int(binary.BigEndian.Uint32(c[8:12]))
		cbits := binary.BigEndian.Uint32(c[12:16])
		cnt := 1 << cbits
		if nph-len(phrases) < cnt {
			cnt = nph - len(phrases)
		}
		for i := 0; i < cnt; i++ {
			o := int(binary.BigEndian.Uint16(c[16+i*2:]))
			w := binary.BigEndian.Uint16(c[16+o:])
			plen := int(w & 0x7FFF)
			phrases = append(phrases, cdicPhrase{
				term: (w & 0x8000) != 0,
				data: c[18+o : 18+o+plen],
			})
		}
	}

	var unpack func(in []byte, depth int) ([]byte, error)
	unpack = func(in []byte, depth int) ([]byte, error) {
		if depth > 16 {
			return nil, fmt.Errorf("HUFF/CDIC 递归过深")
		}
		out := make([]byte, 0, len(in)*2)
		bitsLeft := len(in) * 8
		buf := make([]byte, len(in)+8)
		copy(buf, in)
		pos := 0
		x := binary.BigEndian.Uint64(buf[0:8])
		n := 32

		for {
			if n <= 0 {
				pos += 4
				x = binary.BigEndian.Uint64(buf[pos : pos+8])
				n += 32
			}
			code := uint32((x >> n) & 0xFFFFFFFF)
			v := dict1[code>>24]
			codelen := int(v & 0x1F)
			var mc uint32
			if (v & 0x80) == 0 {
				for codelen < 32 && code < mincode[codelen] {
					codelen++
				}
				mc = maxcode[codelen]
			} else {
				mc = (((v >> 8) + 1) << (32 - codelen)) - 1
			}
			if codelen <= 0 || codelen > 32 {
				return nil, fmt.Errorf("HUFF 码长非法: %d", codelen)
			}
			n -= codelen
			bitsLeft -= codelen
			if bitsLeft < 0 {
				break
			}
			var r uint32
			if codelen < 32 {
				r = (mc - code) >> (32 - codelen)
			} else {
				r = mc - code
			}
			if int(r) >= len(phrases) {
				return nil, fmt.Errorf("CDIC 索引越界: %d >= %d", r, len(phrases))
			}
			p := phrases[r]
			if p.term {
				out = append(out, p.data...)
			} else {
				sub, err := unpack(p.data, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, sub...)
			}
		}
		return out, nil
	}

	return unpack(src, 0)
}
