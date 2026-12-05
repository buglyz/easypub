package desktop

import "image"

// SplitConfig 描述章节切分相关参数（与原版 EasyPub config.xml 对齐）。
type SplitConfig struct {
	Mode                  string   // auto | simple | full | count | whole
	SplitCount            int      // 按字数分章时的每章字数
	FullReg               string   // 完整正则
	SimpleRegP1           string   // 简易正则前段
	SimpleRegP2           int      // 0=阿拉伯数字, 1=中文数字
	SimpleRegP3           string   // 简易正则尾段
	SimpleRegExt          string   // 简易正则扩展尾段
	SimpleRegLeadingSpace bool     // 允许行首空白
	AdditionalReg         []string // 附加正则列表
	RemoveBlankLine       bool     // 删除空行
	AddSpace              bool     // 段间加空行
	AddSpaceCount         int      // 空行数
	ForceEmptyChapter     bool     // 保留空章节
}

// StyleConfig 描述排版与阅读器字体参数。
type StyleConfig struct {
	LineHeight int     // 行高 %
	FontSize   int     // 字号 %
	MarginTop  int     // 段前距 px
	Indent     float64 // 首行缩进 em
	TextAlign  int     // 0=justify,1=left,2=center,3=right
	FontIndex  int     // ereaders.xml 阅读器索引
}

// AdvancedConfig 描述 MOBI / 输出与窗口设置。
type AdvancedConfig struct {
	EnableMobi        bool
	OutputToSrc       bool
	OutputFolder      string
	KindleGenExe      string
	KindleGenCompress int // 0/1/2
	KindleGenOption   string
	AlwaysOnTop       bool
}

// EReaderOption 描述 ereaders.xml 中的阅读器字体方案。
type EReaderOption struct {
	Index int
	Name  string
	Fonts []string
}

// PresetConfig 描述 config.xml 中预定义正则模板列表。
type PresetConfig struct {
	FullRegs       []string
	AdditionalRegs []string
}

// Config 是桌面端完整配置快照。
type Config struct {
	WorkDir      string
	ConfigPath   string
	EReadersPath string
	Split        SplitConfig
	Style        StyleConfig
	Advanced     AdvancedConfig
	Presets      PresetConfig
	EReaders     []EReaderOption
}

// LoadedBook 描述已导入的 TXT 文件摘要。
type LoadedBook struct {
	Path          string
	FileName      string
	SizeBytes     int64
	Encoding      string
	TotalLines    int
	TotalChars    int
	InferredTitle string
}

// ChapterItem 是可视化章节管理器中的单条章节记录。
// State: normal(正常) | excluded(移出目录/合并到上一章) | purged(彻底删除正文)
type ChapterItem struct {
	ID        int
	Title     string
	StartLine int // 1-based 原始起始行
	EndLine   int // 1-based 原始结束行(含)
	LineCount int
	CharCount int
	State     string
	Custom    bool // 手动按行号插入的章节
}

// ChapterPreview 返回单章排版段落与原始行文本。
type ChapterPreview struct {
	Title      string
	StartLine  int
	EndLine    int
	CharCount  int
	Paragraphs []string
	RawLines   []string
	Truncated  bool
}

// CoverInfo 描述自定义封面图片预览（包含已解码图像供 Native UI 直接渲染）。
type CoverInfo struct {
	Path  string
	Name  string
	Image image.Image
	Raw   []byte
	MIME  string
}

// ConvertRequest 是桌面端单本转换请求。
type ConvertRequest struct {
	Title          string
	Author         string
	OutputPath     string
	CoverImagePath string
	Split          SplitConfig
	Style          StyleConfig
	Advanced       AdvancedConfig
	Chapters       []ChapterItem
}

// ConvertResponse 是单本转换结果。
type ConvertResponse struct {
	EpubPath     string
	MobiPath     string
	ChapterCount int
	Encoding     string
	DurationMs   int64
}

// BatchRequest 是批量目录转换请求。
type BatchRequest struct {
	InputDir     string
	OutputDir    string
	Author       string
	SkipExisting bool
	Jobs         int
	EnableMobi   bool
	FontIndex    int
	ConfigPath   string
	EReadersPath string
	Advanced     AdvancedConfig
}

// BatchItemResult 是批量模式单文件结果。
type BatchItemResult struct {
	Input    string
	FileName string
	Output   string
	Encoding string
	Chapters int
	Status   string // ok | skipped | failed
	Error    string
}

// BatchResponse 是批量目录转换汇总。
type BatchResponse struct {
	OutputDir  string
	Total      int
	Succeeded  int
	Skipped    int
	Failed     int
	DurationMs int64
	Items      []BatchItemResult
}
