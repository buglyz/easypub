// Package mobi 提供纯 Go 原生 EPUB → MOBI 转换引擎（默认内置，零外部依赖，全平台可用），
// 同时保留可选调用本机外部 kindlegen 二进制文件的兼容模式。
package mobi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Options 控制 MOBI 转换行为。
type Options struct {
	// Compress 压缩级别：0=不压缩(-c0)、1=PalmDOC LZ77(-c1，默认)、2=HUFF/CDIC(-c2)。
	Compress int
	// UseExternal 为 true 时改用外部 kindlegen 可执行文件（默认 false，直接使用纯 Go 内置引擎）。
	UseExternal bool
	// ExeName 外部 kindlegen 可执行文件名（仅 UseExternal=true 时使用）。
	ExeName string
	// SearchDirs 外部 kindlegen 查找目录列表。
	SearchDirs []string
	// ExtraOptions 透传给外部 kindlegen 的附加参数。
	ExtraOptions string
	// Quiet 为 true 时抑制外部进程输出。
	Quiet bool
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

// Convert 将 epubPath 转换为同目录同名 .mobi（默认走纯 Go 内置引擎）。
func Convert(opt Options, baseDir, epubPath string) (string, error) {
	return ConvertContext(context.Background(), opt, baseDir, epubPath)
}

// ConvertContext 同 Convert，支持通过 ctx 取消转换。
func ConvertContext(ctx context.Context, opt Options, baseDir, epubPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !opt.UseExternal {
		return ConvertBuiltin(ctx, opt.Compress, epubPath)
	}
	return convertExternal(ctx, opt, baseDir, epubPath)
}

// FindExe 返回外部 kindlegen 完整路径，找不到时返回错误。
func FindExe(opt Options, baseDir string) (string, error) {
	name := opt.ExeName
	if name == "" {
		name = "kindlegen"
	}
	for _, d := range opt.SearchDirs {
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) {
			d = filepath.Join(baseDir, d)
		}
		p := filepath.Join(d, name)
		if fileExists(p) {
			return p, nil
		}
	}
	if p := filepath.Join(baseDir, name); fileExists(p) {
		return p, nil
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	alt := strings.TrimSuffix(name, ".exe")
	for _, suffix := range []string{".exe", ""} {
		candidate := alt + suffix
		if p, err := exec.LookPath(candidate); err == nil {
			return p, nil
		}
		if p := filepath.Join(baseDir, candidate); fileExists(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("kindlegen 未找到: %s", name)
}

func convertExternal(ctx context.Context, opt Options, baseDir, epubPath string) (string, error) {
	exePath, err := FindExe(opt, baseDir)
	if err != nil {
		return "", err
	}
	args := []string{epubPath}
	switch opt.Compress {
	case 0:
		args = append(args, "-c0")
	case 1:
		args = append(args, "-c1")
	case 2:
		args = append(args, "-c2")
	}
	if opt.ExtraOptions != "" {
		extra, err := splitExtraOptions(opt.ExtraOptions)
		if err != nil {
			return "", fmt.Errorf("kindlegen 附加参数非法: %w", err)
		}
		args = append(args, extra...)
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, exePath, args...)
	if opt.Quiet {
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	cmd.Stdin = nil
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			mobiPath := mobiPathFor(epubPath)
			if fileExistsNonEmpty(mobiPath) {
				return mobiPath, nil
			}
		}
		return "", fmt.Errorf("kindlegen 执行失败: %w", err)
	}
	mobiPath := mobiPathFor(epubPath)
	if !fileExistsNonEmpty(mobiPath) {
		return "", fmt.Errorf("kindlegen 退出成功但未生成有效 mobi: %s", mobiPath)
	}
	return mobiPath, nil
}

func splitExtraOptions(s string) ([]string, error) {
	for _, r := range s {
		if strings.ContainsRune(";|&$`<>(){}", r) || r == '\n' || r == '\r' {
			return nil, fmt.Errorf("含非法字符 %q", r)
		}
		if !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return nil, fmt.Errorf("含不可打印字符")
		}
	}
	fields := strings.Fields(s)
	if len(fields) > 32 {
		return nil, fmt.Errorf("参数过多(%d)", len(fields))
	}
	return fields, nil
}

func mobiPathFor(epubPath string) string {
	ext := filepath.Ext(epubPath)
	return strings.TrimSuffix(epubPath, ext) + ".mobi"
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func fileExistsNonEmpty(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir() && info.Size() > 0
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
