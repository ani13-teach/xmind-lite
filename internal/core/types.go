// Package core edits modern XMind archives without converting unedited content.
package core

// Error is a stable machine-readable application error.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// View is the editable projection; the document retains all original fields.
type View struct {
	Sheets   []SheetView `json:"sheets"`
	Warnings []string    `json:"warnings"`
}
type SheetView struct {
	ID                 string             `json:"id"`
	Title              string             `json:"title"`
	Root               *NodeView          `json:"root"`
	Structure          string             `json:"structure"`
	Theme              string             `json:"theme"`
	StructuralReadOnly bool               `json:"structuralReadOnly"`
	Relationships      []RelationshipView `json:"relationships"`
	Boundaries         []BoundaryView     `json:"boundaries"`
	Summaries          []SummaryView      `json:"summaries"`
}
type NodeView struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Children []*NodeView    `json:"children"`
	Style    map[string]any `json:"style"`
	Note     string         `json:"note"`
	Href     string         `json:"href"`
	Labels   []string       `json:"labels"`
	Image    *ImageView     `json:"image"`
}

type ImageView struct {
	Resource string  `json:"resource"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	MIME     string  `json:"mime"`
}

type RelationshipView struct {
	ID    string         `json:"id"`
	From  string         `json:"from"`
	To    string         `json:"to"`
	Title string         `json:"title"`
	Style map[string]any `json:"style,omitempty"`
}

type BoundaryView struct {
	ID     string         `json:"id"`
	Parent string         `json:"parent"`
	Start  int            `json:"start"`
	End    int            `json:"end"`
	Title  string         `json:"title"`
	Style  map[string]any `json:"style,omitempty"`
}
type SummaryView BoundaryView

// Operation uses stable node IDs. For add, id is optional and can be supplied
// to refer to that newly created node in subsequent operations in the same batch.
// Index is a zero-based position; omitted means append. Root move/delete is forbidden.
type Operation struct {
	Op        string         `json:"op"`
	ID        string         `json:"id,omitempty"`
	Parent    string         `json:"parent,omitempty"`
	Title     *string        `json:"title,omitempty"`
	Index     *int           `json:"index,omitempty"`
	Style     map[string]any `json:"style,omitempty"`
	Structure string         `json:"structure,omitempty"`
	Theme     string         `json:"theme,omitempty"`
	Reset     bool           `json:"reset,omitempty"`
	Content   map[string]any `json:"content,omitempty"`
	// supplied retains JSON field presence, including false and empty values.
	supplied map[string]bool
}
type Change struct {
	Op string `json:"op"`
	ID string `json:"id"`
}
type SaveOptions struct {
	InPlace      bool
	Overwrite    bool
	ExpectedHash string
}
type SaveResult struct {
	Path   string `json:"path"`
	Hash   string `json:"hash"`
	Backup string `json:"backup,omitempty"`
}
