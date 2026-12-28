package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// client talks to the server under test. Each bot sends an address of its own
// in X-Forwarded-For, the way a proxy in front of the server would, so the
// limits per address see a crowd and not one machine.
type client struct {
	base   string
	http   *http.Client
	cookie string
}

func newClient(base, password string, conns int) (*client, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	// A crowd aimed at the wrong address does real damage.
	if host := u.Hostname(); host != "127.0.0.1" && host != "localhost" && !strings.HasSuffix(host, ".internal") {
		return nil, fmt.Errorf("refusing to send bots to %s: only a local or .internal copy", host)
	}
	c := &client{base: strings.TrimRight(base, "/"), http: &http.Client{
		Timeout:   60 * time.Second,
		Transport: &http.Transport{MaxIdleConns: 2 * conns, MaxIdleConnsPerHost: 2 * conns},
	}}
	body, _ := json.Marshal(map[string]string{"password": password})
	resp, err := c.http.Post(c.base+"/api/admin/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if len(resp.Cookies()) == 0 {
		return nil, fmt.Errorf("login refused: %s", resp.Status)
	}
	c.cookie = resp.Cookies()[0].Name + "=" + resp.Cookies()[0].Value
	return c, nil
}

// address is the made-up private address of a visitor.
func address(bot uint32) string {
	return fmt.Sprintf("10.%d.%d.%d", bot>>16&255, bot>>8&255, bot&255)
}

// send makes one request. admin adds the owner's session.
func (c *client) send(method, path string, visitor uint32, admin bool, body, dst any) (int, error) {
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Forwarded-For", address(visitor))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if admin {
		req.Header.Set("Cookie", c.cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	switch d := dst.(type) {
	case nil:
	case *[]byte:
		*d = data
	default:
		if resp.StatusCode < 300 {
			return resp.StatusCode, json.Unmarshal(data, dst)
		}
	}
	return resp.StatusCode, nil
}

// must is send for the set-up, where anything but want is an error.
func (c *client) must(method, path string, want int, body, dst any) error {
	var raw []byte
	status, err := c.send(method, path, 0, true, body, &raw)
	if err != nil {
		return err
	}
	if status != want {
		return fmt.Errorf("%s %s: %d %s", method, path, status, raw)
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}
