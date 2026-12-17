package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalRemote(t *testing.T) {
	for raw, want := range map[string]string{
		"git@Git.Example:team/App.git":                      "git.example/team/App",
		"https://user:private@git.example:443/team/App.git": "git.example/team/App",
		"ssh://git@git.example:2222/team/App.git":           "git.example:2222/team/App",
		"http://git.example:80/team/App/":                   "git.example/team/App",
		"git.example:2222/team/App":                         "git.example:2222/team/App",
	} {
		k, r, e := parseRemote(raw)
		if e != nil || k != want || r != "team/App" {
			t.Fatalf("canonical key %s repo %s err %v", k, r, e)
		}
	}
	for _, raw := range []string{"", "file:///tmp/team/app", "/tmp/test", "git.example/team/..", "https://git.example/team/app?token=private", "git.example:99999/team/app"} {
		if _, _, e := parseRemote(raw); e == nil {
			t.Errorf("accepted invalid remote")
		}
	}
}

func TestBindingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "servers: []\nprojects:\n  - {remote: 'git@git.example:team/app.git', server: 'https://ci.example', repo: team/app}\n"
	if e := os.WriteFile(path, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := load(path)
	if e != nil || c.Projects[0].Remote != "git.example/team/app" {
		t.Fatal("binding read")
	}
	body += "  - {remote: 'https://git.example/team/app', server: 'https://ci2.example', repo: team/app}\n"
	if e = os.WriteFile(path, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = load(path); e == nil {
		t.Fatal("duplicate binding")
	}
}

func TestResumeFirstLogin(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "config.yaml")
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer valid" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/user":
			fmt.Fprint(w, `{"login":"tester"}`)
		case "/api/repos/team/app":
			fmt.Fprint(w, `{"slug":"team/app"}`)
		default:
			t.Error("unexpected call")
			w.WriteHeader(404)
		}
	}))
	defer api.Close()
	s := service{file: path}
	input := saveServerInput{Server: api.URL + "/team/app/7", Remote: "git@git.example:team/app.git"}
	a := projectInput{Remote: input.Remote}
	if _, e := s.saveServer(ctx, input); e != nil {
		t.Fatal(e)
	}
	state := func(pending bool, token string) {
		t.Helper()
		c, e := load(path)
		if e != nil || len(c.Servers) != 1 || len(c.Projects) != 1 || c.Projects[0].Pending != pending || c.Servers[0].Token != token || c.Servers[0].URL != api.URL {
			t.Fatal("unexpected stored state")
		}
	}
	state(true, "")
	v, e := (service{file: path}).resolve(ctx, a)
	if e != nil || v.(object)["bound"] != false || v.(object)["pending"] != true {
		t.Fatal("must resume unfinished login")
	}
	if e = importToken(path, api.URL, strings.NewReader("invalid"), true); e == nil {
		t.Fatal("bad credential accepted")
	}
	state(true, "")
	if e = importToken(path, api.URL, strings.NewReader("valid\r\n"), true); e != nil {
		t.Fatal(e)
	}
	state(true, "valid")
	if _, e = s.bind(ctx, bindInput{projectInput: a, Server: api.URL}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.saveServer(ctx, input); e != nil {
		t.Fatal(e)
	}
	if e = importToken(path, api.URL, strings.NewReader("invalid"), true); e == nil {
		t.Fatal("invalid replacement accepted")
	}
	state(false, "valid")
	for _, u := range []string{"https://user:pass@ci.example", "https://ci.example/?access_token=secret", "https://ci.example:99999", "https://other.example", "file:///tmp"} {
		if _, err := s.saveServer(ctx, saveServerInput{Server: u, Remote: a.Remote}); err == nil {
			t.Error("unexpected server change")
		}
	}
	state(false, "valid")
}
