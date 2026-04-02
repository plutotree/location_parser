# 中国地址解析器 (Go 版)

[![Go](https://img.shields.io/badge/Go-1.21+-blue.svg)](https://go.dev/)

Go 语言实现的中国地址解析工具，移植自 [JioNLP](https://github.com/dongrixinyu/JioNLP) 的 `LocationParser`。

词典数据通过 `go:embed` 内嵌到库中，**无需额外部署词典文件**，import 后即可直接使用。

## 功能

将中文地址字符串解析出省、市、县（区）三级行政区划信息，支持：

- ✅ 完整地址解析（如 "广东省广州市天河区体育西路"）
- ✅ 简称/别名匹配（如 "成都" → 四川省成都市）
- ✅ 自由文本中提取地址（如 "成都和西安是西部大开发先锋城市"）
- ✅ 旧地名自动转新地名（如 "美溪区" → "伊美区"）
- ✅ 别名歧义处理（如 "重庆路" 不会匹配为重庆市）
- ✅ 可选的乡镇、村社区五级解析

## 安装

```bash
go get github.com/plutotree/location_parser
```

## 快速开始

```go
package main

import (
    "encoding/json"
    "fmt"
    "log"

    locationparser "github.com/plutotree/location_parser"
)

func main() {
    p := locationparser.NewLocationParser()

    result, err := p.Parse(
        "深圳市南山区科技园",
        false,  // townVillage: 是否解析乡镇/村级地址
        true,   // change2new:  是否将旧地名自动转为新地名
    )
    if err != nil {
        log.Printf("解析失败: %v", err)
        return
    }

    jsonBytes, _ := json.MarshalIndent(result, "", "  ")
    fmt.Println(string(jsonBytes))
}
```

**输出结果**：

```json
{
  "province": "广东省",
  "city": "深圳市",
  "county": "南山区",
  "detail": "科技园",
  "full_location": "广东省深圳市南山区科技园",
  "orig_location": "深圳市南山区科技园"
}
```

## API 说明

### `NewLocationParser() *LocationParser`

创建解析器实例。

### `Parse(text string, townVillage, change2new bool) (*LocationResult, error)`

解析地址文本，返回结构化结果。词典数据已内嵌，无需指定路径。

| 参数 | 类型 | 说明 |
|---|---|---|
| `text` | `string` | 待解析的地址文本 |
| `townVillage` | `bool` | 是否解析到乡镇/村级（五级地址） |
| `change2new` | `bool` | 是否将旧地名自动转为最新地名 |

### `LocationResult` 返回结构

| 字段 | 类型 | 说明 |
|---|---|---|
| `Province` | `string` | 省/自治区/直辖市 |
| `City` | `string` | 地级市/自治州 |
| `County` | `string` | 区/县/县级市 |
| `Town` | `string` | 乡镇/街道（需启用 `townVillage`） |
| `Village` | `string` | 村/社区（需启用 `townVillage`） |
| `Detail` | `string` | 详细地址（路名、门牌号等） |
| `FullLocation` | `string` | 补全后的完整地址 |
| `OrigLocation` | `string` | 原始输入文本 |

JSON 序列化字段名：`province`、`city`、`county`、`town`、`village`、`detail`、`full_location`、`orig_location`。

## 更多示例

```go
p := locationparser.NewLocationParser()

// 简称/别名自动补全
p.Parse("成都高新区", false, true)
// → 四川省 / 成都市 / 高新区

// 自由文本提取
p.Parse("成都和西安是西部大开发先锋城市", false, true)
// → 四川省 / 成都市（取文本中首个出现的城市）

// 旧地名自动转新
p.Parse("黑龙江伊春市美溪区", false, true)
// → 黑龙江省 / 伊春市 / 伊美区

// 保留旧地名
p.Parse("黑龙江伊春市美溪区", false, false)
// → 黑龙江省 / 伊春市 / 美溪区
```

## 测试

```bash
# 运行所有单元测试
go test -v ./...

# 运行特定测试组
go test -v -run TestAliasDisambiguation ./...

# 运行性能基准
go test -bench=. -benchmem ./...
```

## 代码结构

```
├── dictionary/                   # 内嵌词典数据（通过 go:embed 编译到二进制）
│   ├── china_location.txt
│   └── china_location_change.txt
├── embed.go                      # go:embed 声明
├── types.go                      # 数据类型定义
├── loader.go                     # 词典数据解析
├── parser.go                     # 核心解析逻辑
├── parser_test.go                # 单元测试 & 基准测试
├── go.mod
└── README.md
```

## 性能

- 首次加载词典约 30ms（后续调用自动复用缓存）
- 单次解析约 0.6ms（遍历 ~3000+ 行政区划条目）
