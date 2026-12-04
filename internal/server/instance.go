package server

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"xmindlite/internal/core"
)

const instanceName = "instance.json"

type runningInstance struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func (a *app) registerInstance(address string) error {
	b, e := json.Marshal(runningInstance{URL: address, Token: a.token, PID: os.Getpid()})
	if e != nil {
		return e
	}
	return atomicCacheWrite(filepath.Join(a.profileDir, instanceName), b)
}

func validInstance(instance runningInstance) bool {
	u, e := url.Parse(instance.URL)
	if e != nil || u.Scheme != "http" || u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	host, port, e := net.SplitHostPort(u.Host)
	if e != nil {
		return false
	}
	ip := net.ParseIP(host)
	n, e := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || e != nil || n < 1 || n > 65535 || instance.PID <= 0 {
		return false
	}
	token, e := hex.DecodeString(instance.Token)
	return e == nil && len(token) == 32
}

func readRunningInstance(dir string) (runningInstance, error) {
	var instance runningInstance
	b, e := regularBytes(filepath.Join(dir, instanceName), 4096)
	if e != nil {
		return instance, e
	}
	if e = json.Unmarshal(b, &instance); e != nil {
		return instance, e
	}
	if !validInstance(instance) {
		return instance, appError("INVALID_INSTANCE", "运行实例地址或凭证无效")
	}
	return instance, nil
}

func probeInstance(client *http.Client, instance runningInstance) bool {
	req, e := http.NewRequest(http.MethodGet, instance.URL+"api/instance", nil)
	if e != nil {
		return false
	}
	req.Header.Set("X-XMind-Token", instance.Token)
	response, e := client.Do(req)
	if e != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	var result struct {
		OK   bool `json:"ok"`
		Data struct {
			PID int `json:"pid"`
		} `json:"data"`
	}
	if e = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&result); e != nil {
		return false
	}
	return result.OK && result.Data.PID == instance.PID
}

func reuseRunningInstance(options Options, lockError error) error {
	var problem *core.Error
	if !errors.As(lockError, &problem) || problem.Code != "PROFILE_BUSY" {
		return lockError
	}
	dir := options.ProfileDir
	var e error
	if dir == "" {
		dir, e = defaultProfileDir()
		if e != nil {
			return e
		}
	}
	// Never follow redirects or use environment proxies when checking a local instance.
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 250 * time.Millisecond, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	deadline := time.Now().Add(2 * time.Second)
	for {
		instance, e := readRunningInstance(dir)
		if e == nil && probeInstance(client, instance) {
			fmt.Fprintln(os.Stderr, "XMind Lite 本机界面："+instance.URL)
			if options.OpenBrowser {
				if e = options.openPage(instance.URL); e != nil {
					return fmt.Errorf("无法自动打开浏览器，请打开 %s：%w", instance.URL, e)
				}
			}
			return nil
		}
		if time.Now().After(deadline) {
			return lockError
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (options Options) openPage(address string) error {
	if options.browserOpener != nil {
		return options.browserOpener(address)
	}
	return openBrowser(address)
}
