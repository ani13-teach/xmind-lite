package core

import (
	"archive/zip"
	"encoding/json"
	"io"
)

// The one supported archive-level reference is metadata.activeSheetId. Preserve
// all other metadata and only repair this pointer if sheet deletion removed it.
func (d *Document) repairedMetadata(file *zip.File) ([]byte, bool, error) {
	r, err := file.Open()
	if err != nil {
		return nil, false, err
	}
	data, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	closeErr := r.Close()
	if err != nil {
		return nil, false, err
	}
	if closeErr != nil {
		return nil, false, closeErr
	}
	value, err := decodeJSON(data)
	if err != nil {
		return nil, false, err
	}
	metadata := obj(value)
	active := stringOf(metadata["activeSheetId"])
	if active == "" {
		return nil, false, nil
	}
	for _, sheet := range d.sheets {
		if stringOf(obj(sheet)["id"]) == active {
			return nil, false, nil
		}
	}
	metadata["activeSheetId"] = stringOf(obj(d.sheets[0])["id"])
	replacement, err := json.Marshal(metadata)
	return replacement, true, err
}
