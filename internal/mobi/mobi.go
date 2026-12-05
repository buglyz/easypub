// Package mobi 提供纯 Go 原生 EPUB → MOBI6 转换引擎（零外部依赖，全平台可用）。
package mobi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Options 控制 MOBI 转换行为。
type Options struct {
	// Compress 压缩级别：0=不压缩(-c0)、1=PalmDOC LZ77(-c1，默认)、2=HUFF/CDIC(-c2)。
	Compress int
}

// ConvertBuiltin 使用纯 Go 内置引擎将 epubPath 转换为同目录同名 .mobi 文件。
// compress: 0=无压缩, 1=PalmDOC LZ77, 2=HUFF/CDIC。
func ConvertBuiltin(ctx context.Context, compress int, epubPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	book, err := readEPUB(epubPath)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	flat := flattenBookToMOBIHTML(book)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	outPath := mobiPathFor(epubPath)
	if err := buildMOBIFile(book, flat, compress, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

// ConvertContext 将 epubPath 转换为同目录同名 .mobi，支持通过 ctx 取消。
func ConvertContext(ctx context.Context, opt Options, epubPath string) (string, error) {
	return ConvertBuiltin(ctx, opt.Compress, epubPath)
}

func mobiPathFor(epubPath string) string {
	ext := filepath.Ext(epubPath)
	return strings.TrimSuffix(epubPath, ext) + ".mobi"
}

func writeFileAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".easypub-mobi-*.tmp")
	if err != nil {
		return fmt.Errorf("创建 MOBI 临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入 MOBI 失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("落盘 MOBI 失败: %w", err)
	}
	ok = true
	return nil
}
