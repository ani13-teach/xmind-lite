package core

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Native XMind style.properties use strings (including pt lengths); customWidth
// is a numeric topic field. Unrecognized properties never enter the projection.
var styleProperties = map[string]string{
	"fontFamily": "fo:font-family", "fontSize": "fo:font-size",
	"bold": "fo:font-weight", "italic": "fo:font-style", "underline": "fo:text-decoration",
	"textColor": "fo:color", "fillColor": "svg:fill", "borderColor": "border-line-color", "lineColor": "line-color",
	"borderWidth": "border-line-width", "lineWidth": "line-width", "shape": "shape-class", "align": "fo:text-align",
	"lineStyle": "line-pattern", "lineShape": "line-class", "width": "",
}
var shapeClasses = map[string]string{
	"rounded": "org.xmind.topicShape.roundedRect", "rect": "org.xmind.topicShape.rect",
	"ellipse": "org.xmind.topicShape.ellipse", "diamond": "org.xmind.topicShape.diamond",
}
var lineClasses = map[string]string{
	"curve": "org.xmind.branchConnection.bight", "straight": "org.xmind.branchConnection.straight", "elbow": "org.xmind.branchConnection.elbow",
}

func numeric(v any) (float64, bool) {
	if n, ok := v.(json.Number); ok {
		f, err := n.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	if v == nil {
		return 0, false
	}
	r := reflect.ValueOf(v)
	var n float64
	switch r.Kind() {
	case reflect.Float32, reflect.Float64:
		n = r.Float()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n = float64(r.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n = float64(r.Uint())
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}
func colorValid(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
func validateStyle(style map[string]any) error {
	for key, value := range style {
		if _, ok := styleProperties[key]; !ok {
			return problem("INVALID_STYLE", "不支持的样式属性："+key)
		}
		if value == nil {
			continue
		}
		valid := false
		switch key {
		case "fontFamily":
			s, ok := value.(string)
			valid = ok && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 200 && !strings.ContainsAny(s, "\x00\r\n")
		case "fontSize", "borderWidth", "lineWidth", "width":
			n, ok := numeric(value)
			lo, hi := 0.0, 12.0
			if key == "fontSize" {
				lo, hi = 8, 72
			}
			if key == "width" {
				lo, hi = 60, 600
			}
			valid = ok && n >= lo && n <= hi
		case "bold", "italic", "underline":
			_, valid = value.(bool)
		case "textColor", "fillColor", "borderColor", "lineColor":
			s, ok := value.(string)
			valid = ok && colorValid(s)
		case "shape":
			s, ok := value.(string)
			_, exists := shapeClasses[s]
			valid = ok && exists
		case "align":
			s, ok := value.(string)
			valid = ok && (s == "left" || s == "center" || s == "right")
		case "lineStyle":
			s, ok := value.(string)
			valid = ok && (s == "solid" || s == "dashed")
		case "lineShape":
			s, ok := value.(string)
			_, exists := lineClasses[s]
			valid = ok && exists
		}
		if !valid {
			return problem("INVALID_STYLE", "样式属性类型或范围不合法："+key)
		}
	}
	return nil
}
func nativeValue(key string, value any) string {
	switch key {
	case "fontSize", "borderWidth", "lineWidth":
		n, _ := numeric(value)
		return strconv.FormatFloat(n, 'f', -1, 64) + "pt"
	case "bold":
		if value.(bool) {
			return "bold"
		}
		return "normal"
	case "italic":
		if value.(bool) {
			return "italic"
		}
		return "normal"
	case "underline":
		if value.(bool) {
			return "underline"
		}
		return "none"
	case "shape":
		return shapeClasses[value.(string)]
	case "lineShape":
		return lineClasses[value.(string)]
	case "lineStyle":
		if value == "dashed" {
			return "dash"
		}
		return "solid"
	default:
		return value.(string)
	}
}
func parseLength(v any) (float64, bool) {
	if s, ok := v.(string); ok {
		s = strings.TrimSuffix(s, "pt")
		n, err := strconv.ParseFloat(s, 64)
		return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return numeric(v)
}
func reverseClass(classes map[string]string, native string) (string, bool) {
	for k, v := range classes {
		if v == native {
			return k, true
		}
	}
	return "", false
}
func projectStyle(node map[string]any) map[string]any {
	out := map[string]any{}
	properties := obj(obj(node["style"])["properties"])
	for key, prop := range styleProperties {
		var value any
		raw, exists := properties[prop]
		if key == "width" {
			raw, exists = node["customWidth"]
		}
		if !exists {
			continue
		}
		switch key {
		case "fontSize", "borderWidth", "lineWidth", "width":
			n, ok := parseLength(raw)
			if !ok {
				continue
			}
			value = n
		case "bold":
			s := stringOf(raw)
			switch s {
			case "bold", "600", "700", "800", "900":
				value = true
			case "normal", "100", "200", "300", "400", "500":
				value = false
			default:
				continue
			}
		case "italic":
			switch raw {
			case "italic":
				value = true
			case "normal":
				value = false
			default:
				continue
			}
		case "underline":
			s, ok := raw.(string)
			if !ok {
				continue
			}
			if strings.Contains(s, "underline") {
				value = true
			} else if s == "none" || s == "" || strings.Contains(s, "line-through") {
				value = false
			} else {
				continue
			}
		case "shape":
			s, ok := reverseClass(shapeClasses, stringOf(raw))
			if !ok {
				continue
			}
			value = s
		case "lineShape":
			s, ok := reverseClass(lineClasses, stringOf(raw))
			if !ok && raw == "org.xmind.branchConnection.roundedElbow" {
				s, ok = "elbow", true
			}
			if !ok {
				continue
			}
			value = s
		case "lineStyle":
			switch raw {
			case "solid":
				value = "solid"
			case "dash", "dashed":
				value = "dashed"
			default:
				continue
			}
		default:
			value = raw
		}
		if validateStyle(map[string]any{key: value}) == nil {
			out[key] = value
		}
	}
	return out
}

// editStyle only owns the enumerated properties. It preserves style IDs,
// unknown style metadata/properties, and all other topic fields.
func decorationWithoutUnderline(raw any) []string {
	out := []string{}
	for _, token := range strings.Fields(stringOf(raw)) {
		if token != "underline" && token != "none" {
			out = append(out, token)
		}
	}
	return out
}
func clearUnderline(properties map[string]any) {
	remaining := decorationWithoutUnderline(properties["fo:text-decoration"])
	if len(remaining) == 0 {
		delete(properties, "fo:text-decoration")
	} else {
		properties["fo:text-decoration"] = strings.Join(remaining, " ")
	}
}

func editStyle(node map[string]any, changes map[string]any, reset bool) error {
	if err := validateStyle(changes); err != nil {
		return err
	}
	style := obj(node["style"])
	if raw, exists := node["style"]; exists && raw != nil && style == nil {
		return problem("INVALID_STYLE", "原始 style 不是对象，无法安全修改")
	}
	properties := obj(style["properties"])
	if raw, exists := style["properties"]; exists && raw != nil && properties == nil {
		return problem("INVALID_STYLE", "原始样式 properties 不是对象，无法安全修改")
	}
	if reset {
		// Only reset overrides we can actually project. Unknown native values
		// (e.g. an unsupported shape/line class) must not disappear silently.
		for key := range projectStyle(node) {
			if key == "width" {
				delete(node, "customWidth")
			} else if key == "underline" {
				clearUnderline(properties)
			} else {
				delete(properties, styleProperties[key])
			}
		}
	}
	for key, value := range changes {
		if key == "width" {
			if value == nil {
				delete(node, "customWidth")
			} else {
				n, _ := numeric(value)
				node["customWidth"] = n
			}
			continue
		}
		prop := styleProperties[key]
		if value == nil {
			if key == "underline" {
				clearUnderline(properties)
			} else {
				delete(properties, prop)
			}
			continue
		}
		if style == nil {
			style = map[string]any{"id": newID()}
			node["style"] = style
		}
		if properties == nil {
			properties = map[string]any{}
			style["properties"] = properties
		}
		if key == "underline" {
			other := decorationWithoutUnderline(properties[prop])
			if value.(bool) {
				other = append(other, "underline")
			}
			if len(other) == 0 {
				properties[prop] = "none"
			} else {
				properties[prop] = strings.Join(other, " ")
			}
		} else {
			properties[prop] = nativeValue(key, value)
		}
	}
	return nil
}
