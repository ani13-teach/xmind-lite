package core

import (
	"fmt"
	"strconv"
	"unicode/utf8"
)

// ValidateJSONEncoding prevents encoding/json from silently replacing malformed
// UTF-8 and unpaired UTF-16 surrogate escapes with the replacement character.
func ValidateJSONEncoding(data []byte) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("JSON 必须使用有效 UTF-8 编码")
	}
	inString := false
	for i := 0; i < len(data); i++ {
		if data[i] == '"' {
			inString = !inString
			continue
		}
		if !inString || data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) {
			return fmt.Errorf("字符串转义未结束")
		}
		if data[i] != 'u' {
			continue
		}
		if i+4 >= len(data) {
			return fmt.Errorf("Unicode 转义不完整")
		}
		value, e := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if e != nil {
			return fmt.Errorf("Unicode 转义不合法")
		}
		i += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return fmt.Errorf("存在孤立的 Unicode 低代理项")
		}
		if value >= 0xd800 && value <= 0xdbff {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return fmt.Errorf("Unicode 高代理项缺少配对")
			}
			low, e := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if e != nil || low < 0xdc00 || low > 0xdfff {
				return fmt.Errorf("Unicode 代理项配对不合法")
			}
			i += 6
		}
	}
	return nil
}

// ValidateJSON also rejects duplicate fields, trailing data and deep nesting.
func ValidateJSON(data []byte) error { _, e := decodeJSON(data); return e }
