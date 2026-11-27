package core

import "testing"

// Exhaustively compare a same-parent move against explicit set membership.
func TestRangeRepairAllSmallMoves(t *testing.T) {
	const n = 6
	for start := 0; start < n; start++ {
		for end := start; end < n; end++ {
			for from := range n {
				for to := range n {
					order := []int{0, 1, 2, 3, 4, 5}
					order = append(order[:from], order[from+1:]...)
					order = append(order, 0)
					copy(order[to+1:], order[to:])
					order[to] = from
					min, max := n, -1
					for i, x := range order {
						if x >= start && x <= end {
							if i < min {
								min = i
							}
							if i > max {
								max = i
							}
						}
					}
					raw := map[string]any{"range": makeRange(start, end)}
					d := &Document{sheetObjects: map[string][]nativeObject{"s": {{kind: "boundary", owner: map[string]any{"id": "p"}, raw: raw, start: start, end: end}}}}
					e := d.repairRanges("s", childEdit{from: "p", to: "p", removed: from, inserted: to})
					if max-min != end-start {
						if e == nil {
							t.Fatalf("accepted split: %d %d %d %d", start, end, from, to)
						}
					} else if e != nil || raw["range"] != makeRange(min, max) {
						t.Fatalf("range %d,%d after %d -> %d: got %v %v, want %d,%d", start, end, from, to, raw["range"], e, min, max)
					}
				}
			}
		}
	}
}
