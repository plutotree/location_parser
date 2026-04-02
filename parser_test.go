package locationparser

import (
	"testing"
)

// newTestParser 创建一个预加载好词典的解析器
func newTestParser(t *testing.T) *LocationParser {
	t.Helper()
	p := NewLocationParser()
	// 预热：触发词典加载
	_, err := p.Parse("北京", false, true)
	if err != nil {
		t.Fatalf("初始化解析器失败: %v", err)
	}
	return p
}

// ---------- 基础功能测试 ----------

func TestParseBasicCases(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name     string
		input    string
		wantProv string
		wantCity string
		wantCnty string
	}{
		{
			name:     "完整省市区",
			input:    "北京市海淀区西二旗北路",
			wantProv: "北京市",
			wantCity: "北京市",
			wantCnty: "海淀区",
		},
		{
			name:     "省市区三级",
			input:    "湖南省长沙市岳麓区",
			wantProv: "湖南省",
			wantCity: "长沙市",
			wantCnty: "岳麓区",
		},
		{
			name:     "省市区带详细地址",
			input:    "广东省广州市天河区体育西路",
			wantProv: "广东省",
			wantCity: "广州市",
			wantCnty: "天河区",
		},
		{
			name:     "别名匹配带补全",
			input:    "深圳市南山区科技园",
			wantProv: "广东省",
			wantCity: "深圳市",
			wantCnty: "南山区",
		},
		{
			name:     "蒙古族自治县别名匹配",
			input:    "喀左旗覃家岗街道梨树湾村芭蕉沟村民小组临.222号",
			wantProv: "辽宁省",
			wantCity: "朝阳市",
			wantCnty: "喀喇沁左翼蒙古族自治县",
		},
		{
			name:     "青海西宁三级",
			input:    "青海西宁城中区",
			wantProv: "青海省",
			wantCity: "西宁市",
			wantCnty: "城中区",
		},
		{
			name:     "上海嘉定区",
			input:    "上海市嘉定区太原路99号",
			wantProv: "上海市",
			wantCity: "上海市",
			wantCnty: "嘉定区",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Province != tc.wantProv {
				t.Errorf("省份不匹配: got %q, want %q", result.Province, tc.wantProv)
			}
			if result.City != tc.wantCity {
				t.Errorf("城市不匹配: got %q, want %q", result.City, tc.wantCity)
			}
			if result.County != tc.wantCnty {
				t.Errorf("区县不匹配: got %q, want %q", result.County, tc.wantCnty)
			}
		})
	}
}

// ---------- 别名误匹配消歧测试 ----------

func TestAliasDisambiguation(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name     string
		input    string
		wantProv string
		wantCity string
		wantCnty string
		desc     string // 测试目的说明
	}{
		{
			name:     "太原路不误匹配太原市",
			input:    "上海市嘉定区太原路99号",
			wantProv: "上海市",
			wantCity: "上海市",
			wantCnty: "嘉定区",
			desc:     "太原路中的'太原'不应匹配到山西省太原市",
		},
		{
			name:     "重庆路不误匹配重庆市",
			input:    "北海市重庆路其仓11号",
			wantProv: "广西壮族自治区",
			wantCity: "北海市",
			wantCnty: "",
			desc:     "重庆路中的'重庆'不应匹配到重庆市",
		},
		{
			name:     "青海西宁不误匹配海西州",
			input:    "青海西宁城中区",
			wantProv: "青海省",
			wantCity: "西宁市",
			wantCnty: "城中区",
			desc:     "'青海西宁'中的'海西'不应匹配到海西蒙古族藏族自治州",
		},
		{
			name:     "科尔沁左翼后旗不误匹配科尔沁区",
			input:    "科尔沁左翼后旗",
			wantProv: "内蒙古自治区",
			wantCity: "通辽市",
			wantCnty: "科尔沁左翼后旗",
			desc:     "不应误匹配到科尔沁区",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Province != tc.wantProv {
				t.Errorf("[%s] 省份不匹配: got %q, want %q", tc.desc, result.Province, tc.wantProv)
			}
			if result.City != tc.wantCity {
				t.Errorf("[%s] 城市不匹配: got %q, want %q", tc.desc, result.City, tc.wantCity)
			}
			if result.County != tc.wantCnty {
				t.Errorf("[%s] 区县不匹配: got %q, want %q", tc.desc, result.County, tc.wantCnty)
			}
		})
	}
}

// ---------- 省级别名优先级测试 ----------

func TestProvinceLevelPriority(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name     string
		input    string
		wantProv string
		wantCity string
		desc     string
	}{
		{
			name:     "海南省优先于海南州",
			input:    "海南大学",
			wantProv: "海南省",
			wantCity: "",
			desc:     "'海南'应优先匹配省级而非海南藏族自治州",
		},
		{
			name:     "海南藏族自治州全名匹配",
			input:    "海南藏族自治州",
			wantProv: "青海省",
			wantCity: "海南藏族自治州",
			desc:     "海南藏族自治州全名应匹配到青海省",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Province != tc.wantProv {
				t.Errorf("[%s] 省份不匹配: got %q, want %q", tc.desc, result.Province, tc.wantProv)
			}
			if result.City != tc.wantCity {
				t.Errorf("[%s] 城市不匹配: got %q, want %q", tc.desc, result.City, tc.wantCity)
			}
		})
	}
}

// ---------- 旧地名转新地名测试 ----------

func TestOldToNewLocationName(t *testing.T) {
	p := newTestParser(t)

	t.Run("伊春美溪区转伊美区", func(t *testing.T) {
		result, err := p.Parse("黑龙江伊春市美溪区", false, true)
		if err != nil {
			t.Fatalf("解析出错: %v", err)
		}
		if result.Province != "黑龙江省" {
			t.Errorf("省份不匹配: got %q, want %q", result.Province, "黑龙江省")
		}
		if result.City != "伊春市" {
			t.Errorf("城市不匹配: got %q, want %q", result.City, "伊春市")
		}
		if result.County != "伊美区" {
			t.Errorf("区县不匹配: got %q, want %q（旧地名'美溪区'应自动转为'伊美区'）", result.County, "伊美区")
		}
	})

	t.Run("不转新地名", func(t *testing.T) {
		result, err := p.Parse("黑龙江伊春市美溪区", false, false)
		if err != nil {
			t.Fatalf("解析出错: %v", err)
		}
		// change2new=false 时应保留旧地名
		if result.County != "美溪区" {
			t.Errorf("区县不匹配: got %q, want %q（change2new=false 时应保留旧地名）", result.County, "美溪区")
		}
	})
}

// ---------- 多城市/仅含城市名的文本测试 ----------

func TestMultipleCityMention(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name     string
		input    string
		wantProv string
		wantCity string
	}{
		{
			name:     "成都和西安取第一个",
			input:    "成都和西安是西部大开发先锋城市。",
			wantProv: "四川省",
			wantCity: "成都市",
		},
		{
			name:     "仅含一个城市别名",
			input:    "成都是西部大开发先锋城市。",
			wantProv: "四川省",
			wantCity: "成都市",
		},
		{
			name:     "西安交通大学",
			input:    "西安交通大学",
			wantProv: "陕西省",
			wantCity: "西安市",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Province != tc.wantProv {
				t.Errorf("省份不匹配: got %q, want %q", result.Province, tc.wantProv)
			}
			if result.City != tc.wantCity {
				t.Errorf("城市不匹配: got %q, want %q", result.City, tc.wantCity)
			}
		})
	}
}

// ---------- 无法识别地址测试 ----------

func TestUnrecognizedAddress(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name  string
		input string
	}{
		{"纯英文", "Hello World"},
		{"无地名", "今天天气不错"},
		{"空字符串", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Province != "" {
				t.Errorf("应无法识别省份, got %q", result.Province)
			}
			if result.City != "" {
				t.Errorf("应无法识别城市, got %q", result.City)
			}
			if result.County != "" {
				t.Errorf("应无法识别区县, got %q", result.County)
			}
			if result.OrigLocation != tc.input {
				t.Errorf("原始文本应保留: got %q, want %q", result.OrigLocation, tc.input)
			}
		})
	}
}

// ---------- Detail 字段测试 ----------

func TestDetailExtraction(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name       string
		input      string
		wantDetail string
	}{
		{
			name:       "提取路名门牌号",
			input:      "北京市海淀区西二旗北路",
			wantDetail: "西二旗北路",
		},
		{
			name:       "广州体育西路",
			input:      "广东省广州市天河区体育西路",
			wantDetail: "体育西路",
		},
		{
			name:       "无详细地址",
			input:      "湖南省长沙市岳麓区",
			wantDetail: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.Detail != tc.wantDetail {
				t.Errorf("Detail 不匹配: got %q, want %q", result.Detail, tc.wantDetail)
			}
		})
	}
}

// ---------- FullLocation 字段测试 ----------

func TestFullLocation(t *testing.T) {
	p := newTestParser(t)

	tests := []struct {
		name             string
		input            string
		wantFullLocation string
	}{
		{
			name:             "省市区加详细地址",
			input:            "广东省广州市天河区体育西路",
			wantFullLocation: "广东省广州市天河区体育西路",
		},
		{
			name:             "直辖市省市不重复",
			input:            "北京市海淀区西二旗北路",
			wantFullLocation: "北京市海淀区西二旗北路",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := p.Parse(tc.input, false, true)
			if err != nil {
				t.Fatalf("解析出错: %v", err)
			}
			if result.FullLocation != tc.wantFullLocation {
				t.Errorf("FullLocation 不匹配: got %q, want %q", result.FullLocation, tc.wantFullLocation)
			}
		})
	}
}

// ---------- 辅助函数单元测试 ----------

func TestRuneIndex(t *testing.T) {
	tests := []struct {
		text string
		sub  string
		want int
	}{
		{"成都武侯区", "成都", 0},
		{"成都武侯区", "武侯", 2},
		{"成都武侯区", "深圳", -1},
		{"abc", "bc", 1},
		{"", "a", -1},
		{"abc", "", -1},
		{"青海西宁", "海西", 1},
	}

	for _, tc := range tests {
		got := runeIndex([]rune(tc.text), []rune(tc.sub))
		if got != tc.want {
			t.Errorf("runeIndex(%q, %q) = %d, want %d", tc.text, tc.sub, got, tc.want)
		}
	}
}

func TestRuneContains(t *testing.T) {
	tests := []struct {
		text string
		sub  string
		want bool
	}{
		{"成都武侯区", "成都", true},
		{"成都武侯区", "深圳", false},
		{"北京市海淀区", "海淀", true},
	}

	for _, tc := range tests {
		got := runeContains([]rune(tc.text), []rune(tc.sub))
		if got != tc.want {
			t.Errorf("runeContains(%q, %q) = %v, want %v", tc.text, tc.sub, got, tc.want)
		}
	}
}

func TestHasDuplicate(t *testing.T) {
	tests := []struct {
		nums []int
		want bool
	}{
		{[]int{1, 2, 3}, false},
		{[]int{1, 2, 2}, true},
		{[]int{}, false},
		{[]int{5}, false},
	}

	for _, tc := range tests {
		got := hasDuplicate(tc.nums)
		if got != tc.want {
			t.Errorf("hasDuplicate(%v) = %v, want %v", tc.nums, got, tc.want)
		}
	}
}

func TestFindMostCommon(t *testing.T) {
	tests := []struct {
		nums []int
		want int
	}{
		{[]int{1, 2, 2, 3}, 2},
		{[]int{5, 5, 5}, 5},
		{[]int{1}, 1},
	}

	for _, tc := range tests {
		got := findMostCommon(tc.nums)
		if got != tc.want {
			t.Errorf("findMostCommon(%v) = %d, want %d", tc.nums, got, tc.want)
		}
	}
}

func TestMinInt(t *testing.T) {
	tests := []struct {
		nums []int
		want int
	}{
		{[]int{3, 1, 2}, 1},
		{[]int{5}, 5},
		{[]int{}, 0},
		{[]int{-1, 0, 1}, -1},
	}

	for _, tc := range tests {
		got := minInt(tc.nums)
		if got != tc.want {
			t.Errorf("minInt(%v) = %d, want %d", tc.nums, got, tc.want)
		}
	}
}

// ---------- 性能基准测试 ----------

func BenchmarkParse(b *testing.B) {
	p := NewLocationParser()

	// 预热
	_, err := p.Parse("北京市海淀区", false, true)
	if err != nil {
		b.Fatalf("初始化失败: %v", err)
	}

	testInputs := []string{
		"北京市海淀区西二旗北路",
		"广东省广州市天河区体育西路",
		"上海市嘉定区太原路99号",
		"青海西宁城中区",
		"喀左旗覃家岗街道梨树湾村芭蕉沟村民小组临.222号",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		input := testInputs[i%len(testInputs)]
		_, _ = p.Parse(input, false, true)
	}
}

func BenchmarkParseParallel(b *testing.B) {
	// 注意：当前实现修改共享状态，不支持并发
	// 此测试用于未来并发安全优化后的基准
	p := NewLocationParser()

	_, err := p.Parse("北京市海淀区", false, true)
	if err != nil {
		b.Fatalf("初始化失败: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = p.Parse("广东省广州市天河区体育西路", false, true)
	}
}
