package core

import (
	"encoding/json"
	"math"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

var contentFields = fieldSet("note href labels image")
var imageFields = fieldSet("data width height")
var relationshipFields = fieldSet("from to title")
var rangeFields = fieldSet("start end title")

func number(value any) (float64, bool) {
	var n float64
	switch v := value.(type) {
	case json.Number:
		var err error
		n, err = v.Float64()
		if err != nil {
			return 0, false
		}
	case float64:
		n = v
	case float32:
		n = float64(v)
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case int32:
		n = float64(v)
	case uint:
		n = float64(v)
	case uint64:
		n = float64(v)
	case uint32:
		n = float64(v)
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

func rangeIndex(value any) (int, bool) {
	if v, ok := value.(json.Number); ok {
		n, e := v.Int64()
		return int(n), e == nil && n >= 0 && n < MaxTopics
	}
	n, ok := number(value)
	if !ok || n < 0 || n >= MaxTopics || n != math.Trunc(n) {
		return 0, false
	}
	return int(n), true
}

func imageDimension(value any) (float64, bool) {
	n, ok := number(value)
	return n, ok && n > 0 && n <= maxImageDimension
}

func httpHref(s string) bool {
	if s == "" || strings.ContainsRune(s, '\\') || strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsFunc(s, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Opaque == "" && u.Hostname() != "" && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https"))
}

func contentText(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok && len(s) <= maxTitleBytes && utf8.ValidString(s)
}

func contentLabels(value any) ([]string, bool) {
	switch a := value.(type) {
	case []any:
		if a == nil {
			return nil, false
		}
		out := make([]string, 0, len(a))
		for _, v := range a {
			s, ok := contentText(v)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	case []string:
		if a == nil {
			return nil, false
		}
		for _, v := range a {
			if _, ok := contentText(v); !ok {
				return nil, false
			}
		}
		return append([]string{}, a...), true
	default:
		return nil, false
	}
}

func validateContent(o Operation) error {
	bad := func(field string) error {
		return problem("INVALID_OPERATION", o.Op+" 的 content 字段不合法："+field)
	}
	c := o.Content
	if c == nil {
		return bad("content")
	}
	var fields map[string]bool
	switch o.Op {
	case "content":
		fields = contentFields
	case "relationship-add", "relationship-update":
		fields = relationshipFields
	default:
		fields = rangeFields
	}
	if strings.HasSuffix(o.Op, "-add") {
		for k := range fields {
			if _, ok := c[k]; !ok {
				return bad(k)
			}
		}
	}
	for k, v := range c {
		if !fields[k] {
			return bad(k)
		}
		switch k {
		case "note", "title", "href", "from", "to":
			s, ok := contentText(v)
			if !ok || (k == "href" && s != "" && !httpHref(s)) || ((k == "from" || k == "to") && !validID(s)) {
				return bad(k)
			}
		case "start", "end":
			if _, ok := rangeIndex(v); !ok {
				return bad(k)
			}
		case "labels":
			if _, ok := contentLabels(v); !ok {
				return bad(k)
			}
		case "image":
			if v == nil {
				continue
			}
			m := obj(v)
			if len(m) != len(imageFields) || hasUnknownFields(m, imageFields) {
				return bad(k)
			}
			data, ok := m["data"].(string)
			if !ok || !validImageDataURL(data) {
				return bad("image.data")
			}
			for _, dim := range []string{"width", "height"} {
				if _, ok := imageDimension(m[dim]); !ok {
					return bad("image." + dim)
				}
			}
		}
	}
	return nil
}

func (d *Document) editContent(id string, c map[string]any) error {
	r, ok := d.index[id]
	if !ok {
		return problem("NODE_NOT_FOUND", "找不到节点："+id)
	}
	n := r.node
	if v, exists := c["note"]; exists {
		notes := obj(n["notes"])
		if notes == nil && v != "" {
			notes = map[string]any{}
			n["notes"] = notes
		}
		if notes != nil {
			delete(notes, "realHTML")
			delete(notes, "html")
			plain := obj(notes["plain"])
			if plain == nil && v != "" {
				plain = map[string]any{}
				notes["plain"] = plain
			}
			if plain != nil {
				plain["content"] = v
			} else {
				delete(notes, "plain")
			}
			if len(notes) == 0 {
				delete(n, "notes")
			}
		} else {
			delete(n, "notes")
		}
	}
	if v, exists := c["href"]; exists {
		if v == "" {
			delete(n, "href")
		} else {
			n["href"] = v
		}
	}
	if v, exists := c["labels"]; exists {
		labels, _ := contentLabels(v)
		n["labels"] = labels
	}
	if v, exists := c["image"]; exists {
		if v == nil {
			delete(n, "image")
		} else {
			m := obj(v)
			resource, err := d.addImage(stringOf(m["data"]))
			if err != nil {
				return err
			}
			native := obj(n["image"])
			if native == nil {
				native = map[string]any{}
				n["image"] = native
			}
			width, _ := imageDimension(m["width"])
			height, _ := imageDimension(m["height"])
			native["src"], native["width"], native["height"] = "xap:"+resource, width, height
		}
	}
	return nil
}

func (d *Document) projectContent(n *NodeView, raw map[string]any) {
	n.Note = stringOf(obj(obj(raw["notes"])["plain"])["content"])
	if href := stringOf(raw["href"]); httpHref(href) {
		n.Href = href
	}
	n.Labels = []string{}
	for _, label := range array(raw["labels"]) {
		if s, ok := label.(string); ok {
			n.Labels = append(n.Labels, s)
		}
	}
	if labels, ok := raw["labels"].([]string); ok {
		n.Labels = append(n.Labels, labels...)
	}
	image := obj(raw["image"])
	name := strings.TrimPrefix(stringOf(image["src"]), "xap:")
	if asset, ok := d.imageResource(name); ok {
		w, wok := imageDimension(image["width"])
		h, hok := imageDimension(image["height"])
		if !wok {
			w = float64(asset.width)
		}
		if !hok {
			h = float64(asset.height)
		}
		n.Image = &ImageView{Resource: name, Width: w, Height: h, MIME: asset.mime}
	}
}
