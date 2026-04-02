package locationparser

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// RawProvinceData 省级原始数据
type RawProvinceData struct {
	Alias     string
	AdminCode string
}

// RawCityData 市级原始数据
type RawCityData struct {
	Aliases   []string
	AdminCode string
}

// RawCountyData 县级原始数据
type RawCountyData struct {
	Alias     string
	AdminCode string
}

// ChinaLocationData 加载后的中国地名原始数据
type ChinaLocationData struct {
	// Provinces: 省名 -> 信息
	Provinces map[string]*RawProvinceData
	// Cities: 省名 -> 市名 -> 信息
	Cities map[string]map[string]*RawCityData
	// Counties: 省名 -> 市名 -> 县名 -> 信息
	Counties map[string]map[string]map[string]*RawCountyData
	// TownVillages: "省名+市名+县名" -> 乡镇名 -> 村名列表
	TownVillages map[string]map[string][]string
	// ProvinceOrder 保持省份顺序
	ProvinceOrder []string
}

// LocationChangeData 地名变更数据
type LocationChangeData struct {
	OldLoc [3]NamePair // [省, 市, 县] 的旧名(全名+别名)
	NewLoc [3]string   // [省, 市, 县] 的新名
}

// countLeadingTabs 计算行首的 tab 数量
func countLeadingTabs(s string) int {
	count := 0
	for _, ch := range s {
		if ch == '\t' {
			count++
		} else {
			break
		}
	}
	return count
}

// loadChinaLocation 从字节数据加载中国地名词典
func loadChinaLocation(data []byte, detail bool) (*ChinaLocationData, error) {
	result := &ChinaLocationData{
		Provinces:    make(map[string]*RawProvinceData),
		Cities:       make(map[string]map[string]*RawCityData),
		Counties:     make(map[string]map[string]map[string]*RawCountyData),
		TownVillages: make(map[string]map[string][]string),
	}

	var curProvince, curCity, curCounty, curTown string

	scanner := bufio.NewScanner(bytes.NewReader(data))
	buf := make([]byte, 0, 1024*1024)
	scanner.Buffer(buf, 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimRight(line, "\r")
		if len(line) == 0 {
			continue
		}

		tabCount := countLeadingTabs(line)
		trimmed := strings.TrimLeft(line, "\t")

		switch {
		case tabCount == 0: // 省级
			parts := strings.Split(trimmed, "\t")
			if len(parts) != 3 {
				continue
			}
			curProvince = parts[0]
			result.Provinces[curProvince] = &RawProvinceData{
				AdminCode: parts[1],
				Alias:     parts[2],
			}
			result.ProvinceOrder = append(result.ProvinceOrder, curProvince)
			if result.Cities[curProvince] == nil {
				result.Cities[curProvince] = make(map[string]*RawCityData)
			}
			if result.Counties[curProvince] == nil {
				result.Counties[curProvince] = make(map[string]map[string]*RawCountyData)
			}

		case tabCount == 1: // 市级
			parts := strings.Split(trimmed, "\t")
			if len(parts) != 3 {
				continue
			}
			curCity = parts[0]
			aliases := strings.Split(parts[2], "/")
			result.Cities[curProvince][curCity] = &RawCityData{
				AdminCode: parts[1],
				Aliases:   aliases,
			}
			if result.Counties[curProvince][curCity] == nil {
				result.Counties[curProvince][curCity] = make(map[string]*RawCountyData)
			}

		case tabCount == 2: // 县/区级
			parts := strings.Split(trimmed, "\t")
			if len(parts) != 3 {
				continue
			}
			curCounty = parts[0]
			result.Counties[curProvince][curCity][curCounty] = &RawCountyData{
				AdminCode: parts[1],
				Alias:     parts[2],
			}
			if detail {
				key := curProvince + curCity + curCounty
				if result.TownVillages[key] == nil {
					result.TownVillages[key] = make(map[string][]string)
				}
			}

		case tabCount == 3: // 乡镇/街道
			if !detail {
				continue
			}
			curTown = trimmed
			key := curProvince + curCity + curCounty
			if _, ok := result.TownVillages[key]; ok {
				if result.TownVillages[key][curTown] == nil {
					result.TownVillages[key][curTown] = []string{}
				}
			}

		case tabCount >= 4: // 村/社区
			if !detail {
				continue
			}
			village := trimmed
			key := curProvince + curCity + curCounty
			if townMap, ok := result.TownVillages[key]; ok {
				townMap[curTown] = append(townMap[curTown], village)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取地名词典出错: %w", err)
	}

	return result, nil
}

// loadChinaLocationChange 从字节数据加载中国地名变更词典
func loadChinaLocationChange(data []byte) ([]LocationChangeData, error) {
	var result []LocationChangeData

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) == 0 {
			continue
		}

		parts := strings.SplitN(line, "=>", 2)
		if len(parts) != 2 {
			continue
		}

		origParts := strings.Split(parts[0], "\t")
		newParts := strings.Split(parts[1], "\t")

		item := LocationChangeData{}

		if len(origParts) == 8 { // 县级变更
			item.OldLoc = [3]NamePair{
				{FullName: origParts[2], Alias: origParts[3]},
				{FullName: origParts[4], Alias: origParts[5]},
				{FullName: origParts[6], Alias: origParts[7]},
			}
			if len(newParts) >= 3 {
				item.NewLoc = [3]string{newParts[0], newParts[1], newParts[2]}
			}
		} else if len(origParts) == 6 { // 市级变更
			item.OldLoc = [3]NamePair{
				{FullName: origParts[2], Alias: origParts[3]},
				{FullName: origParts[4], Alias: origParts[5]},
				{FullName: "", Alias: ""},
			}
			if len(newParts) >= 2 {
				item.NewLoc = [3]string{newParts[0], newParts[1], ""}
			}
		} else {
			continue
		}

		result = append(result, item)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取地名变更词典出错: %w", err)
	}

	return result, nil
}
