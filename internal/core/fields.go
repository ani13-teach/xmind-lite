package core

import "strings"

// Keep unknown fields verbatim, but do not change the tree when their semantics
// might include undisclosed references. These are names, not serialization filters.
var sheetFields = fieldSet("id class title rootTopic extensions topicPositioning topicOverlapping coreVersion relationships theme style position legend structureClass revisionId")
var topicFields = fieldSet("id class title children structureClass style position notes href labels image markers attachments extensions summaries boundaries folded branch customWidth")

func fieldSet(names string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(names) {
		out[n] = true
	}
	return out
}
func hasUnknownFields(m map[string]any, allowed map[string]bool) bool {
	for k := range m {
		if !allowed[k] {
			return true
		}
	}
	return false
}
