package locationparser

// NamePair 存储地名的全名和别名
type NamePair struct {
	FullName string // 全名，如 "四川省"、"成都市"、"武侯区"
	Alias    string // 别名，如 "四川"、"成都"、"武侯"
}

// OffsetInfo 存储匹配位置信息
type OffsetInfo struct {
	Pos      int // rune 偏移位置，-1 表示未匹配
	AliasIdx int // 0=全名匹配，1=别名匹配，-1=未匹配
}

// AdminItem 行政区划条目（对应 Python 中 administrative_map_list 的每个元素）
type AdminItem struct {
	AdminCode string
	Province  NamePair
	City      NamePair
	County    NamePair
	IsNew     bool // true=最新地名，false=旧地名

	// 匹配阶段填充
	MatchCount int
	Offsets    [3]OffsetInfo // [省, 市, 县] 的匹配偏移信息
}

// LocationResult 地址解析结果
type LocationResult struct {
	Province     string `json:"province"`
	City         string `json:"city"`
	County       string `json:"county"`
	Town         string `json:"town,omitempty"`
	Village      string `json:"village,omitempty"`
	Detail       string `json:"detail"`
	FullLocation string `json:"full_location"`
	OrigLocation string `json:"orig_location"`
}
