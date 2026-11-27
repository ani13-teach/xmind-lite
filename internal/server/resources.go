package server

import (
	"net/http"
	"strconv"
)

// Called under the session mutex after Host, Origin and token checks.
func (a *app) resourceAPI(w http.ResponseWriter, r *http.Request) {
	if a.doc == nil {
		envelope(w, http.StatusNotFound, nil, appError("NO_DOCUMENT", "尚未打开导图"))
		return
	}
	q := r.URL.Query()
	names := q["name"]
	if len(q) != 1 || len(names) != 1 || names[0] == "" || len(names[0]) > 1024 {
		envelope(w, http.StatusBadRequest, nil, appError("INVALID_RESOURCE", "请指定一个文档图片资源"))
		return
	}
	body, mime, err := a.doc.Resource(names[0])
	if err != nil {
		envelope(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Content-Disposition", "inline")
	_, _ = w.Write(body)
}
