package locationparser

import "embed"

//go:embed dictionary/china_location.txt
var chinaLocationData []byte

//go:embed dictionary/china_location_change.txt
var chinaLocationChangeData []byte

// EmbeddedFS 嵌入的词典文件系统（供外部调试用）
//
//go:embed dictionary
var EmbeddedFS embed.FS
