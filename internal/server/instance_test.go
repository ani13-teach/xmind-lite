package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startInstanceTest(t *testing.T, options Options) (runningInstance, func(), *http.Client) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- Run(options) }()
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(3 * time.Second)
	var instance runningInstance
	for {
		select {
		case e := <-done:
			t.Fatal("service exited before startup", e)
		default:
		}
		var e error
		instance, e = readRunningInstance(options.ProfileDir)
		if e == nil && probeInstance(client, instance) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("service did not start", e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopped := false
	stop := func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		var body struct{ Data struct{ Revision int } }
		req, _ := http.NewRequest("GET", instance.URL+"api/document", nil)
		req.Header.Set("X-XMind-Token", instance.Token)
		response, e := client.Do(req)
		if e != nil {
			t.Error(e)
			return
		}
		json.NewDecoder(response.Body).Decode(&body)
		response.Body.Close()
		request, _ := http.NewRequest("POST", instance.URL+"api/shutdown", bytes.NewReader(jsonBody(map[string]any{"expectedRevision": body.Data.Revision})))
		request.Header.Set("X-XMind-Token", instance.Token)
		response, e = client.Do(request)
		if e != nil {
			t.Error(e)
			return
		}
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		select {
		case e = <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(4 * time.Second):
			t.Error("service did not stop")
		}
	}
	t.Cleanup(stop)
	return instance, stop, client
}

func TestRepeatedLaunchOpensExistingInstanceAndPreservesDocument(t *testing.T) {
	dir := t.TempDir()
	opened := make(chan string, 2)
	instance, stop, client := startInstanceTest(t, Options{ProfileDir: dir, OpenBrowser: true, browserOpener: func(address string) error {
		response, e := http.Get(address)
		if e != nil {
			return e
		}
		response.Body.Close()
		opened <- address
		return nil
	}})
	select {
	case address := <-opened:
		if address != instance.URL {
			t.Fatal("first browser address", address)
		}
	case <-time.After(time.Second):
		t.Fatal("first launch did not open browser")
	}
	request, _ := http.NewRequest("POST", instance.URL+"api/new", strings.NewReader(`{"expectedRevision":0,"title":"保留未保存内容"}`))
	request.Header.Set("X-XMind-Token", instance.Token)
	response, e := client.Do(request)
	if e != nil {
		t.Fatal(e)
	}
	original, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(string(original))
	}
	if e = Run(Options{ProfileDir: dir, OpenBrowser: true, browserOpener: func(address string) error { opened <- address; return nil }}); e != nil {
		t.Fatal("second launch", e)
	}
	select {
	case address := <-opened:
		if address != instance.URL {
			t.Fatal("new instance opened instead", address)
		}
	case <-time.After(time.Second):
		t.Fatal("second launch did not open browser")
	}
	if e = Run(Options{ProfileDir: dir, OpenBrowser: false, browserOpener: func(string) error { t.Error("--no-browser opened browser"); return nil }}); e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", instance.URL+"api/document", nil)
	req.Header.Set("X-XMind-Token", instance.Token)
	response, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	current, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if !bytes.Equal(original, current) {
		t.Fatalf("relaunch changed document:\n%s\n%s", original, current)
	}
	stop()
	if _, e = os.Stat(filepath.Join(dir, instanceName)); !os.IsNotExist(e) {
		t.Fatal("instance address retained after exit", e)
	}
	if _, e = os.Stat(filepath.Join(dir, recoveryName)); e != nil {
		t.Fatal("unsaved recovery lost", e)
	}
}

func TestStaleInstanceReplacedOnFreshStartup(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, instanceName), []byte(`{"url":"http://127.0.0.1:1/","token":"stale","pid":1}`), 0600); e != nil {
		t.Fatal(e)
	}
	instance, stop, _ := startInstanceTest(t, Options{ProfileDir: dir})
	if instance.Token == "stale" || !validInstance(instance) {
		t.Fatal("stale instance retained")
	}
	stop()
	_, stop, _ = startInstanceTest(t, Options{ProfileDir: dir})
	stop()
}

func TestInstanceAddressValidationAndProof(t *testing.T) {
	valid := runningInstance{URL: "http://127.0.0.1:12345/", Token: strings.Repeat("ab", 32), PID: os.Getpid()}
	if !validInstance(valid) {
		t.Fatal("loopback address rejected")
	}
	for _, address := range []string{"https://127.0.0.1:1/", "http://example.com:80/", "http://192.168.1.1:80/", "http://127.0.0.1.evil:80/", "http://user@127.0.0.1:80/", "http://127.0.0.1:0/", "http://127.0.0.1:65536/", "http://127.0.0.1:80/other", "http://127.0.0.1:80/?x=1", "http://127.0.0.1:80/#fragment"} {
		invalid := valid
		invalid.URL = address
		if validInstance(invalid) {
			t.Fatal("unsafe address accepted", address)
		}
	}
	invalid := valid
	invalid.Token = "wrong"
	if validInstance(invalid) {
		t.Fatal("invalid token accepted")
	}
	a := testApp()
	a.token = valid.Token
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.host = r.Host; a.ServeHTTP(w, r) }))
	defer server.Close()
	valid.URL = server.URL + "/"
	if !probeInstance(server.Client(), valid) {
		t.Fatal("authenticated instance not recognized")
	}
	invalid = valid
	invalid.Token = strings.Repeat("cd", 32)
	if probeInstance(server.Client(), invalid) {
		t.Fatal("wrong token accepted")
	}
	invalid = valid
	invalid.PID++
	if probeInstance(server.Client(), invalid) {
		t.Fatal("wrong process accepted")
	}
	if perform(a, "GET", "/api/instance", nil, "", nil).Code != 403 {
		t.Fatal("instance endpoint is public")
	}
	if perform(a, "POST", "/api/instance", []byte(`{}`), a.token, nil).Code != 405 {
		t.Fatal("instance accepts mutation")
	}
}

func TestRepeatedLaunchBrowserFailureIsReported(t *testing.T) {
	dir := t.TempDir()
	_, _, _ = startInstanceTest(t, Options{ProfileDir: dir})
	e := Run(Options{ProfileDir: dir, OpenBrowser: true, browserOpener: func(string) error { return errors.New("browser unavailable") }})
	if e == nil || !strings.Contains(e.Error(), "browser unavailable") {
		t.Fatal("browser failure hidden", e)
	}
}
