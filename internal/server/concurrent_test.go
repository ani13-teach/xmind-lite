package server

import (
	"sync"
	"testing"
)

func TestConcurrentTabsOnlyOneCommit(t *testing.T) {
	a := testApp()
	s := data(t, perform(a, "POST", "/api/new", jsonBody(map[string]string{"title": "root"}), a.token, nil))
	root := s.Document.Sheets[0].Root.ID
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for _, title := range []string{"one", "two"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			w := perform(a, "POST", "/api/apply", jsonBody(map[string]any{"expectedRevision": s.Revision, "operations": []map[string]any{{"op": "update", "id": root, "title": title}}}), a.token, nil)
			statuses <- w.Code
		}(title)
	}
	wg.Wait()
	close(statuses)
	ok, conflict := 0, 0
	for status := range statuses {
		if status == 200 {
			ok++
		} else if status == 409 {
			conflict++
		} else {
			t.Fatal(status)
		}
	}
	if ok != 1 || conflict != 1 || a.revision != 2 {
		t.Fatal("concurrent edit not guarded")
	}
	for _, endpoint := range []string{"/api/new", "/api/open"} {
		w := perform(a, "POST", endpoint, jsonBody(map[string]string{"title": "bad"}), a.token, nil)
		if w.Code != 409 {
			t.Fatal("session replacement unguarded", endpoint, w.Code)
		}
	}
}
func TestStrictRequestJSON(t *testing.T) {
	a := testApp()
	slash := string(rune(92))
	for _, body := range []string{"{\"title\":\"x\",\"title\":\"y\"}", "{\"title\":\"" + slash + "ud800\"}"} {
		w := perform(a, "POST", "/api/new", []byte(body), a.token, nil)
		if w.Code != 400 {
			t.Fatal("bad JSON accepted", w.Code)
		}
	}
}
