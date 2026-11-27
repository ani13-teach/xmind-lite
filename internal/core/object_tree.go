package core

// A tree operation changes at most one direct child per parent. Track the
// removal and insertion instead of materializing every range's members.
type childEdit struct {
	from, to          string
	removed, inserted int // old removal index and post-removal insertion index
	deleting          bool
}

func topicPosition(parent, node map[string]any) int {
	for i, n := range childList(parent) {
		if obj(n)["id"] == node["id"] {
			return i
		}
	}
	return -1
}

func (d *Document) repairRanges(sid string, edit childEdit) error {
	for _, o := range d.sheetObjects[sid] {
		owner := stringOf(o.owner["id"])
		if o.kind == "relationship" || (owner != edit.from && owner != edit.to) {
			continue
		}
		start, end := o.start, o.end
		movedMember := false
		if edit.from == owner {
			if edit.removed < start {
				start--
				end--
			} else if edit.removed <= end {
				if !edit.deleting && edit.to != owner {
					return problem("INVALID_RANGE", "不能把外框或摘要的成员移出其父节点；请先调整对象范围")
				}
				movedMember = !edit.deleting
				end--
			}
		}
		if edit.to == owner {
			i := edit.inserted
			if movedMember {
				switch {
				case end < start:
					start, end = i, i
				case i < start || i > end+1:
					return problem("INVALID_RANGE", "树编辑会拆分外框或摘要的范围；请先调整对象范围")
				default:
					end++
				}
			} else if i <= start {
				start++
				end++
			} else if i <= end {
				return problem("INVALID_RANGE", "树编辑会拆分外框或摘要的范围；请先调整对象范围")
			}
		}
		if end < start {
			o.remove()
			continue
		}
		if start != o.start || end != o.end {
			o.raw["range"] = makeRange(start, end)
		}
	}
	return nil
}

func collectTopicIDs(n map[string]any, out map[string]bool) {
	out[stringOf(n["id"])] = true
	for _, group := range obj(n["children"]) {
		for _, child := range array(group) {
			collectTopicIDs(obj(child), out)
		}
	}
}

func (d *Document) removeDanglingRelationships(sid string, deleted map[string]bool) {
	for _, o := range d.sheetObjects[sid] {
		if o.kind == "relationship" && (deleted[stringOf(o.raw["end1Id"])] || deleted[stringOf(o.raw["end2Id"])]) {
			o.remove()
		}
	}
}

type copyIDs struct {
	ids, used map[string]string
	doc       *Document
}

func (d *Document) copyIDs() *copyIDs { return &copyIDs{map[string]string{}, map[string]string{}, d} }
func (c *copyIDs) renew(raw map[string]any) {
	prev := stringOf(raw["id"])
	for {
		id := c.doc.unusedID()
		if c.used[id] == "" {
			c.ids[prev], c.used[id], raw["id"] = id, prev, id
			return
		}
	}
}
func (c *copyIDs) renewTopics(n map[string]any) {
	c.renew(n)
	for _, group := range obj(n["children"]) {
		for _, v := range array(group) {
			c.renewTopics(obj(v))
		}
	}
	for _, key := range []string{"boundaries", "summaries"} {
		for _, v := range array(n[key]) {
			o := obj(v)
			c.renew(o)
			if key == "summaries" {
				o["topicId"] = c.ids[stringOf(o["topicId"])]
			}
		}
	}
}
func (c *copyIDs) renewRelationship(rel map[string]any) {
	c.renew(rel)
	for _, k := range []string{"end1Id", "end2Id"} {
		rel[k] = c.ids[stringOf(rel[k])]
	}
}

func (d *Document) copyBranchRelationships(source, target map[string]any, c *copyIDs) error {
	for _, o := range d.sheetObjects[stringOf(source["id"])] {
		if o.kind != "relationship" {
			continue
		}
		a, b := c.ids[stringOf(o.raw["end1Id"])] != "", c.ids[stringOf(o.raw["end2Id"])] != ""
		if !a && !b {
			continue
		}
		if !a || !b {
			return problem("INVALID_REFERENCE", "不能复制只包含关系一端的分支；请复制包含两端的分支或整个画布")
		}
		rel, err := cloneObject(o.raw)
		if err != nil {
			return err
		}
		c.renewRelationship(rel)
		refreshEmbeddedStyles(rel)
		if err := appendObject(target, "relationships", rel); err != nil {
			return err
		}
	}
	return nil
}

// A range belongs to the parent and can span siblings not included in a
// branch copy. Require copying the parent rather than dropping that object.
func (d *Document) requireCompleteRangeCopy(source record) error {
	if source.parent == nil {
		return nil
	}
	sid, parent := stringOf(source.sheet["id"]), stringOf(source.parent["id"])
	i := -1
	for j, n := range childList(source.parent) {
		if obj(n)["id"] == source.node["id"] {
			i = j
			break
		}
	}
	for _, o := range d.sheetObjects[sid] {
		if o.kind != "relationship" && o.owner["id"] == parent && o.start <= i && i <= o.end {
			return problem("INVALID_RANGE", "不能单独复制外框或摘要中的成员；请复制其父节点")
		}
	}
	return nil
}
