package locationparser

import (
	"regexp"
	"sort"
	"strings"
)

// LocationParser 中国地址解析器
type LocationParser struct {
	adminMapList         []AdminItem
	municipalitiesCities map[string]bool
	old2newLocMap        map[string][3]string
	townVillageDict      map[string]map[string][]string // "省+市+县" -> 乡镇 -> 村列表
	townVillage          bool
	prepared             bool

	locAliasString         string
	exceptionSuffixPattern *regexp.Regexp
}

// NewLocationParser 创建解析器实例
func NewLocationParser() *LocationParser {
	return &LocationParser{}
}

// runeIndex 在 rune 切片中查找子串，返回 rune 偏移（而非 byte 偏移）
func runeIndex(text []rune, sub []rune) int {
	if len(sub) == 0 || len(sub) > len(text) {
		return -1
	}
	for i := 0; i <= len(text)-len(sub); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			if text[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// runeContains 判断 rune 切片中是否包含子串
func runeContains(text []rune, sub []rune) bool {
	return runeIndex(text, sub) >= 0
}

// prepare 初始化解析器，加载内嵌词典数据
func (p *LocationParser) prepare() error {
	p.municipalitiesCities = map[string]bool{
		"北京": true, "上海": true, "天津": true,
		"重庆": true, "香港": true, "澳门": true,
	}

	p.locAliasString = "【loc_alias】"
	p.exceptionSuffixPattern = regexp.MustCompile(`(【loc_alias】(路|大街|街))`)

	// 从嵌入的词典数据加载
	chinaLoc, err := loadChinaLocation(chinaLocationData, p.townVillage)
	if err != nil {
		return err
	}

	chinaChangeLoc, err := loadChinaLocationChange(chinaLocationChangeData)
	if err != nil {
		return err
	}

	p.mapping(chinaLoc, chinaChangeLoc)

	p.prepared = true
	return nil
}

// mapping 构建行政区划映射表
func (p *LocationParser) mapping(chinaLoc *ChinaLocationData, chinaChangeLoc []LocationChangeData) {
	p.adminMapList = nil
	p.townVillageDict = make(map[string]map[string][]string)

	for _, prov := range chinaLoc.ProvinceOrder {
		provData := chinaLoc.Provinces[prov]

		// 直辖市不添加仅省级的条目（因为一定会匹配到市级）
		if !p.municipalitiesCities[provData.Alias] {
			p.adminMapList = append(p.adminMapList, AdminItem{
				AdminCode: provData.AdminCode,
				Province:  NamePair{FullName: prov, Alias: provData.Alias},
				City:      NamePair{},
				County:    NamePair{},
				IsNew:     true,
				Offsets:   [3]OffsetInfo{{-1, -1}, {-1, -1}, {-1, -1}},
			})
		}

		// 遍历市
		for city, cityData := range chinaLoc.Cities[prov] {
			// 每个市的每个别名都生成一条记录
			for _, alias := range cityData.Aliases {
				p.adminMapList = append(p.adminMapList, AdminItem{
					AdminCode: cityData.AdminCode,
					Province:  NamePair{FullName: prov, Alias: provData.Alias},
					City:      NamePair{FullName: city, Alias: alias},
					County:    NamePair{},
					IsNew:     true,
					Offsets:   [3]OffsetInfo{{-1, -1}, {-1, -1}, {-1, -1}},
				})

				// 遍历县
				if counties, ok := chinaLoc.Counties[prov][city]; ok {
					for county, countyData := range counties {
						countyFullName := county
						if strings.HasSuffix(county, "经济技术开发区") {
							countyFullName = "经济技术开发区"
						}

						p.adminMapList = append(p.adminMapList, AdminItem{
							AdminCode: countyData.AdminCode,
							Province:  NamePair{FullName: prov, Alias: provData.Alias},
							City:      NamePair{FullName: city, Alias: alias},
							County:    NamePair{FullName: countyFullName, Alias: countyData.Alias},
							IsNew:     true,
							Offsets:   [3]OffsetInfo{{-1, -1}, {-1, -1}, {-1, -1}},
						})

						// 乡镇村数据
						if p.townVillage {
							key := prov + city + county
							if tvData, ok := chinaLoc.TownVillages[key]; ok {
								p.townVillageDict[key] = tvData
							}
						}
					}
				}
			}
		}
	}

	// 融入旧地名
	p.old2newLocMap = make(map[string][3]string)

	for _, item := range chinaChangeLoc {
		p.adminMapList = append(p.adminMapList, AdminItem{
			AdminCode: "000000",
			Province:  item.OldLoc[0],
			City:      item.OldLoc[1],
			County:    item.OldLoc[2],
			IsNew:     false,
			Offsets:   [3]OffsetInfo{{-1, -1}, {-1, -1}, {-1, -1}},
		})

		// 构建旧地名到新地名的映射
		key := item.OldLoc[0].FullName + item.OldLoc[1].FullName + item.OldLoc[2].FullName
		p.old2newLocMap[key] = item.NewLoc
	}
}

// processExceptionAlias 处理异常别名（如 "太原路" 中的 "太原"）
func (p *LocationParser) processExceptionAlias(name string, locationText string) bool {
	replaced := strings.Replace(locationText, name, p.locAliasString, 1)
	matched := p.exceptionSuffixPattern.FindString(replaced)
	return matched == "" // 没匹配到异常后缀，说明是正常的地名
}

// getCandidates 从地址中获取所有可能涉及到的候选地址
func (p *LocationParser) getCandidates(locationText string) []int {
	textRunes := []rune(locationText)
	var candidateIdxList []int

	for i := range p.adminMapList {
		item := &p.adminMapList[i]
		count := 0
		item.Offsets = [3]OffsetInfo{{-1, -1}, {-1, -1}, {-1, -1}}

		// 依次尝试匹配省、市、县
		names := [3]NamePair{item.Province, item.City, item.County}

		skip := false
		for idx := 0; idx < 3; idx++ {
			np := names[idx]
			matchFlag := false
			var curName []rune
			var curAlias int

			// 先尝试全名(aliasIdx=0)，再尝试别名(aliasIdx=1)
			for aliasIdx, name := range []string{np.FullName, np.Alias} {
				if name == "" {
					continue
				}
				nameRunes := []rune(name)
				if runeContains(textRunes, nameRunes) {
					// 如果是别名匹配，检查异常后缀
					if aliasIdx == 1 {
						if !p.processExceptionAlias(name, locationText) {
							continue
						}
					}
					matchFlag = true
					curName = nameRunes
					curAlias = aliasIdx
					break
				}
			}

			if matchFlag {
				count++
				pos := runeIndex(textRunes, curName)
				item.Offsets[idx] = OffsetInfo{Pos: pos, AliasIdx: curAlias}

				// 相邻偏移检查：如 "青海西宁" 不应匹配到 "海西"
				if idx == 1 && item.Offsets[0].Pos >= 0 {
					if item.Offsets[1].Pos-item.Offsets[0].Pos == 1 {
						count = 0
						skip = true
						break
					}
				}
				if idx == 2 {
					if item.Offsets[1].Pos >= 0 {
						if item.Offsets[2].Pos-item.Offsets[1].Pos == 1 {
							count = 0
							skip = true
							break
						}
					}
					if item.Offsets[0].Pos >= 0 {
						if item.Offsets[2].Pos-item.Offsets[0].Pos == 1 {
							count = 0
							skip = true
							break
						}
					}
				}
			}
		}

		if skip {
			continue
		}

		if count > 0 {
			// 直辖市处理：如果省的别名是直辖市且在文本中出现，count-1
			if p.municipalitiesCities[item.Province.Alias] {
				provAliasRunes := []rune(item.Province.Alias)
				if runeContains(textRunes, provAliasRunes) {
					count--
				}
			}
			item.MatchCount = count
			candidateIdxList = append(candidateIdxList, i)
		}
	}

	return candidateIdxList
}

// Parse 解析地址
//
// 参数:
//   - locationText: 待解析的地址文本
//   - townVillage: 是否解析到乡镇/村级（五级地址）
//   - change2new: 是否将旧地名自动转为最新地名
func (p *LocationParser) Parse(locationText string, townVillage bool, change2new bool) (*LocationResult, error) {
	p.townVillage = townVillage

	if !p.prepared {
		if err := p.prepare(); err != nil {
			return nil, err
		}
	}

	// 如果需要乡镇村但词典还没加载乡镇村数据
	if p.townVillage && len(p.townVillageDict) == 0 {
		if err := p.prepare(); err != nil {
			return nil, err
		}
	}

	// Step 1: 获取候选
	candidateIdxList := p.getCandidates(locationText)

	if len(candidateIdxList) == 0 {
		result := &LocationResult{
			Detail:       locationText,
			FullLocation: locationText,
			OrigLocation: locationText,
		}
		return result, nil
	}

	// Step 2: 多轮筛选

	// 2.0 去除同一 offset 匹配了多个别名的
	var filtered []int
	for _, idx := range candidateIdxList {
		item := &p.adminMapList[idx]
		offsets := []int{}
		for _, o := range item.Offsets {
			if o.Pos > -1 {
				offsets = append(offsets, o.Pos)
			}
		}
		// 检查是否有重复 offset
		if hasDuplicate(offsets) {
			// 找到重复的 offset 值
			dupVal := findMostCommon(offsets)
			// 找到该重复 offset 对应的匹配信息
			var sameOffsetInfos []OffsetInfo
			for _, o := range item.Offsets {
				if o.Pos == dupVal {
					sameOffsetInfos = append(sameOffsetInfos, o)
				}
			}
			// 如果一个是全名(0)一个是别名(1)，高级别全名+低级别别名→丢弃
			if len(sameOffsetInfos) == 2 &&
				sameOffsetInfos[0].AliasIdx == 0 && sameOffsetInfos[1].AliasIdx == 1 {
				continue // 丢弃
			}
			filtered = append(filtered, idx)
		} else {
			filtered = append(filtered, idx)
		}
	}
	candidateIdxList = filtered

	if len(candidateIdxList) == 0 {
		return &LocationResult{
			Detail:       locationText,
			FullLocation: locationText,
			OrigLocation: locationText,
		}, nil
	}

	// 2.1 找出匹配数量最多的
	maxMatched := 0
	for _, idx := range candidateIdxList {
		if p.adminMapList[idx].MatchCount > maxMatched {
			maxMatched = p.adminMapList[idx].MatchCount
		}
	}
	filtered = nil
	for _, idx := range candidateIdxList {
		if p.adminMapList[idx].MatchCount == maxMatched {
			filtered = append(filtered, idx)
		}
	}
	candidateIdxList = filtered

	// 新旧地名简称相同时，删除旧地名
	if len(candidateIdxList) == 2 {
		a := &p.adminMapList[candidateIdxList[0]]
		b := &p.adminMapList[candidateIdxList[1]]

		// 索引名完全相同
		sameOffsets := a.Offsets[0].Pos == b.Offsets[0].Pos &&
			a.Offsets[1].Pos == b.Offsets[1].Pos &&
			a.Offsets[2].Pos == b.Offsets[2].Pos
		// 别名完全相同
		sameAliasIdx := a.Province.Alias == b.Province.Alias &&
			a.City.Alias == b.City.Alias &&
			a.County.Alias == b.County.Alias

		if sameOffsets || sameAliasIdx {
			var kept []int
			for _, idx := range candidateIdxList {
				if p.adminMapList[idx].IsNew {
					kept = append(kept, idx)
				}
			}
			if len(kept) > 0 {
				candidateIdxList = kept
			}
		}
	}

	// 仅一个候选，直接返回
	if len(candidateIdxList) == 1 {
		return p.getFinalResult(&p.adminMapList[candidateIdxList[0]], locationText, nil, townVillage, change2new), nil
	}

	// 2.2 找出匹配位置最靠前的
	sort.Slice(candidateIdxList, func(i, j int) bool {
		return offsetSum(&p.adminMapList[candidateIdxList[i]]) < offsetSum(&p.adminMapList[candidateIdxList[j]])
	})

	// 过滤：省市县全匹配到时，必须按省<市<县的顺序
	var newCandidates []int
	for _, idx := range candidateIdxList {
		item := &p.adminMapList[idx]
		if p.municipalitiesCities[item.Province.Alias] {
			newCandidates = append(newCandidates, idx)
		} else {
			if item.Offsets[0].Pos != -1 && item.Offsets[1].Pos != -1 && item.Offsets[2].Pos != -1 {
				// 省市县全匹配，检查顺序
				if item.Offsets[0].Pos < item.Offsets[1].Pos && item.Offsets[1].Pos < item.Offsets[2].Pos {
					newCandidates = append(newCandidates, idx)
				}
			} else {
				newCandidates = append(newCandidates, idx)
			}
		}
	}
	candidateIdxList = newCandidates

	if len(candidateIdxList) == 0 {
		return &LocationResult{
			Detail:       locationText,
			FullLocation: locationText,
			OrigLocation: locationText,
		}, nil
	}

	minOffset := offsetSum(&p.adminMapList[candidateIdxList[0]])
	filtered = nil
	for _, idx := range candidateIdxList {
		if offsetSum(&p.adminMapList[idx]) == minOffset {
			filtered = append(filtered, idx)
		}
	}
	candidateIdxList = filtered

	// 2.3 优先匹配全名，过滤别名
	// case 1: 取最小别名标识
	fullAliasList := make([]int, len(candidateIdxList))
	for i, idx := range candidateIdxList {
		fullAliasList[i] = minAliasIdx(&p.adminMapList[idx])
	}
	fullAliasMin := minInt(fullAliasList)
	filtered = nil
	for i, idx := range candidateIdxList {
		if fullAliasList[i] == fullAliasMin {
			filtered = append(filtered, idx)
		}
	}
	candidateIdxList = filtered

	// case 2: 取别名总和最小的
	fullAliasSumList := make([]int, len(candidateIdxList))
	for i, idx := range candidateIdxList {
		fullAliasSumList[i] = sumAliasIdx(&p.adminMapList[idx])
	}
	fullAliasSumMin := minInt(fullAliasSumList)
	filtered = nil
	for i, idx := range candidateIdxList {
		if fullAliasSumList[i] == fullAliasSumMin {
			filtered = append(filtered, idx)
		}
	}
	candidateIdxList = filtered

	// 2.4 全是别名时，匹配级别越高越好（如 "海南" 应匹配省而非州）
	aliasMatchedNums := make([]int, len(candidateIdxList))
	maxAliasMatchedNum := 0
	for i, idx := range candidateIdxList {
		item := &p.adminMapList[idx]
		cnt := 0
		for _, o := range item.Offsets {
			if o.Pos > -1 {
				cnt++
			}
		}
		aliasMatchedNums[i] = cnt
		if cnt > maxAliasMatchedNum {
			maxAliasMatchedNum = cnt
		}
	}

	if fullAliasMin == 1 && maxAliasMatchedNum == 1 {
		// 全是别名且只匹配了一个，按匹配级别排序（省>市>县）
		sort.Slice(candidateIdxList, func(i, j int) bool {
			return firstMatchedLevel(&p.adminMapList[candidateIdxList[i]]) <
				firstMatchedLevel(&p.adminMapList[candidateIdxList[j]])
		})
	}

	// Step 3: 去除重复地名

	// 3.1 新旧地名共存时，保留新地名
	var step3Candidates []int
	for _, idx := range candidateIdxList {
		item := &p.adminMapList[idx]
		if item.AdminCode == "000000" {
			// 旧地址
			if item.Province.FullName == "" || item.City.FullName == "" || item.County.FullName == "" {
				step3Candidates = append(step3Candidates, idx)
				continue
			}

			locKey := item.Province.FullName + item.City.FullName + item.County.FullName
			if newLoc, ok := p.old2newLocMap[locKey]; ok {
				hasNew := false
				for _, otherIdx := range candidateIdxList {
					other := &p.adminMapList[otherIdx]
					if other.AdminCode != "000000" {
						if newLoc[0] == other.Province.FullName &&
							newLoc[1] == other.City.FullName &&
							newLoc[2] == other.County.FullName {
							hasNew = true
							break
						}
					}
				}
				if !hasNew {
					step3Candidates = append(step3Candidates, idx)
				}
			} else {
				step3Candidates = append(step3Candidates, idx)
			}
		} else {
			step3Candidates = append(step3Candidates, idx)
		}
	}
	candidateIdxList = step3Candidates

	if len(candidateIdxList) == 0 {
		return &LocationResult{
			Detail:       locationText,
			FullLocation: locationText,
			OrigLocation: locationText,
		}, nil
	}

	// 3.2 计算县级重名列表
	countyNames := make([]string, len(candidateIdxList))
	for i, idx := range candidateIdxList {
		item := &p.adminMapList[idx]
		o := item.Offsets[2]
		if o.AliasIdx == 0 {
			countyNames[i] = item.County.FullName
		} else {
			countyNames[i] = item.County.Alias
		}
	}

	// 排除因市级有多个别称导致的假重复
	exceptionCounties := map[string]bool{}
	for _, cn := range countyNames {
		if cn == "" {
			continue
		}
		citySet := map[string]bool{}
		for _, idx := range candidateIdxList {
			citySet[p.adminMapList[idx].City.FullName] = true
		}
		if len(citySet) == 1 {
			exceptionCounties[cn] = true
		}
	}

	countyDupList := findDuplicateStrings(countyNames, exceptionCounties)

	// 取第一个作为最终结果
	finalAdmin := &p.adminMapList[candidateIdxList[0]]

	return p.getFinalResult(finalAdmin, locationText, countyDupList, townVillage, change2new), nil
}

// getFinalResult 根据最终匹配结果生成返回值
func (p *LocationParser) getFinalResult(
	finalAdmin *AdminItem, locationText string,
	countyDupList []string, townVillage bool, change2new bool,
) *LocationResult {
	textRunes := []rune(locationText)
	detailIdx := 0

	var finalProv, finalCity, finalCounty string

	countyDupSet := map[string]bool{}
	for _, c := range countyDupList {
		countyDupSet[c] = true
	}

	names := [3]NamePair{finalAdmin.Province, finalAdmin.City, finalAdmin.County}

	for adminIdx := 0; adminIdx < 3; adminIdx++ {
		o := finalAdmin.Offsets[adminIdx]
		if o.Pos == -1 {
			continue
		}

		var matchedName string
		if o.AliasIdx == 0 {
			matchedName = names[adminIdx].FullName
		} else {
			matchedName = names[adminIdx].Alias
		}

		nameLen := len([]rune(matchedName))
		newDetailIdx := o.Pos + nameLen
		if newDetailIdx > detailIdx {
			detailIdx = newDetailIdx
		}

		if !countyDupSet[matchedName] {
			if adminIdx >= 0 {
				finalProv = finalAdmin.Province.FullName
			}
			if adminIdx >= 1 {
				finalCity = finalAdmin.City.FullName
			}
			if adminIdx >= 2 {
				finalCounty = finalAdmin.County.FullName
			}
		} else {
			if o.AliasIdx == 0 {
				finalCounty = finalAdmin.County.FullName
			} else {
				finalCounty = finalAdmin.County.Alias
			}
		}
	}

	// 旧地名转新地名
	if change2new {
		tmpKey := finalProv + finalCity + finalCounty
		if newLoc, ok := p.old2newLocMap[tmpKey]; ok {
			finalProv = newLoc[0]
			finalCity = newLoc[1]
			finalCounty = newLoc[2]
		}
	}

	// 获取详细地址
	var detailPart string
	if detailIdx < len(textRunes) {
		detailPart = string(textRunes[detailIdx:])
	}
	if len(detailPart) > 0 && strings.HasPrefix(detailPart, "县") {
		detailPart = strings.TrimPrefix(detailPart, "县")
	}

	// 去掉 "直辖"
	if finalCity != "" && strings.Contains(finalCity, "直辖") {
		finalCity = ""
	}
	if finalCounty != "" && strings.Contains(finalCounty, "直辖") {
		finalCounty = ""
	}

	// 拼接行政区划部分
	adminPart := ""
	if finalProv != "" {
		adminPart = finalProv
	}
	if finalCity != "" {
		isMuni := false
		for muni := range p.municipalitiesCities {
			if strings.Contains(finalCity, muni) {
				isMuni = true
				break
			}
		}
		if !isMuni {
			adminPart += finalCity
		}
	}
	if finalCounty != "" {
		adminPart += finalCounty
	}

	result := &LocationResult{
		Province:     finalProv,
		City:         finalCity,
		County:       finalCounty,
		Detail:       detailPart,
		FullLocation: adminPart + detailPart,
		OrigLocation: locationText,
	}

	// 获取乡镇村
	if townVillage {
		p.getTownVillage(result)
	}

	return result
}

// getTownVillage 从详细地址中提取乡镇和村信息
func (p *LocationParser) getTownVillage(result *LocationResult) {
	prov := result.Province
	city := result.City
	if city == "" {
		city = "省直辖行政区划"
	}
	county := result.County
	if county == "" {
		county = "市直辖行政区划"
	}

	key := prov + city + county
	townMap, ok := p.townVillageDict[key]
	if !ok {
		return
	}

	// 确定乡镇
	for town, villages := range townMap {
		if strings.Contains(result.Detail, town) {
			result.Town = town

			// 确定村
			for _, village := range villages {
				if strings.Contains(result.Detail, village) {
					result.Village = village
					break
				}
			}
			break
		}
	}
}

// === 辅助函数 ===

func offsetSum(item *AdminItem) int {
	sum := 0
	for _, o := range item.Offsets {
		sum += o.Pos
	}
	return sum
}

func minAliasIdx(item *AdminItem) int {
	min := 999
	for _, o := range item.Offsets {
		if o.Pos > -1 && o.AliasIdx < min {
			min = o.AliasIdx
		}
	}
	if min == 999 {
		return 0
	}
	return min
}

func sumAliasIdx(item *AdminItem) int {
	sum := 0
	for _, o := range item.Offsets {
		if o.Pos > -1 {
			sum += o.AliasIdx
		}
	}
	return sum
}

func firstMatchedLevel(item *AdminItem) int {
	for idx, o := range item.Offsets {
		if o.Pos != -1 {
			return idx
		}
	}
	return 3
}

func hasDuplicate(nums []int) bool {
	seen := map[int]bool{}
	for _, n := range nums {
		if seen[n] {
			return true
		}
		seen[n] = true
	}
	return false
}

func findMostCommon(nums []int) int {
	counts := map[int]int{}
	for _, n := range nums {
		counts[n]++
	}
	maxCount := 0
	maxVal := 0
	for v, c := range counts {
		if c > maxCount {
			maxCount = c
			maxVal = v
		}
	}
	return maxVal
}

func minInt(nums []int) int {
	if len(nums) == 0 {
		return 0
	}
	m := nums[0]
	for _, n := range nums[1:] {
		if n < m {
			m = n
		}
	}
	return m
}

func findDuplicateStrings(names []string, exceptions map[string]bool) []string {
	counts := map[string]int{}
	for _, n := range names {
		if n != "" {
			counts[n]++
		}
	}
	var result []string
	for name, cnt := range counts {
		if cnt > 1 && !exceptions[name] {
			result = append(result, name)
		}
	}
	return result
}
