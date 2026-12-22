package maps

import (
	mapstructure "github.com/go-viper/mapstructure/v2"
)

// 将字典填充到指定类型的结构体。
// 与 [json.Unmarshal] 类似，但传入的是一个 [map[string]any] 对象而非 JSON 格式的字符串。
//
// 入参：
//   - dict: 字典。
//   - output: 结构体指针。
//
// 出参：
//   - 错误信息。如果填充失败，则返回错误信息。
//
// 注意：解码器使用 `json` 标签，并通过 SquashTagOption 将匿名内嵌结构体的
// `json:",inline"` 标签按 squash 处理，确保 `xmaps.Populate` 能展开内嵌字段。
func Populate(dict map[string]any, output any) error {
	config := &mapstructure.DecoderConfig{
		Metadata:         nil,
		Result:           output,
		WeaklyTypedInput: true,
		TagName:          "json",
		SquashTagOption:  "inline",
	}

	decoder, err := mapstructure.NewDecoder(config)
	if err != nil {
		return err
	}

	return decoder.Decode(dict)
}
