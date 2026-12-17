package main

import (
	"context"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTools(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	file := filepath.Join(t.TempDir(), "config.yaml")
	calls := make(chan string, 20)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.Method + " " + r.RequestURI
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.URL.Path == "/api/repos/team/app":
			fmt.Fprint(w, `{"slug":"team/app"}`)
		case r.URL.Path == "/api/user":
			fmt.Fprint(w, `{"login":"user","token":"hidden"}`)
		case strings.Contains(r.URL.Path, "/logs/"):
			fmt.Fprint(w, `[{"out":"old"},{"out":"test-key Authorization: Bearer private"}]`)
		case r.Method == "DELETE":
			w.WriteHeader(204)
		default:
			fmt.Fprint(w, `{"status":"success","number":24,"params":{"value":"hidden"}}`)
		}
	}))
	defer api.Close()
	a, b := mcp.NewInMemoryTransports()
	server, e := newServer(file).Connect(ctx, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	client, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	call := func(name string, args object, wantErr bool, want string) {
		t.Helper()
		res, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "drone_" + name, Arguments: args})
		if e != nil {
			t.Fatal(name, e)
		}
		msg := res.Content[0].(*mcp.TextContent).Text
		if res.IsError != wantErr || !strings.Contains(msg, want) || strings.Contains(msg, "test-key") || strings.Contains(msg, "private") || strings.Contains(msg, "hidden") || strings.Contains(msg, "old") {
			t.Fatalf("%s: %s", name, msg)
		}
	}
	save := func(u, key string) {
		t.Helper()
		if e := configure(file, u, strings.NewReader(key)); e != nil {
			t.Fatal(e)
		}
	}
	user := object{"server": api.URL}
	call("whoami", user, true, api.URL+"/account")
	save("https://other.invalid", "other-key")
	save(api.URL, "bad-key")
	call("whoami", user, true, "AUTH_REQUIRED")
	save(api.URL+"/", "test-key")
	call("whoami", user, false, "user")
	call("list_servers", object{}, false, "other.invalid")
	c, e := load(file)
	if e != nil || len(c.Servers) != 2 || c.Servers[0].Token != "other-key" {
		t.Fatal("instance isolation")
	}
	repo := object{"server": api.URL, "repo": "team/app"}
	call("get_repo", repo, false, "team/app")
	call("list_repos", object{"server": api.URL, "page": 2}, false, "success")
	call("list_builds", repo, false, "success")
	call("create_build", object{"server": api.URL, "repo": "team/app", "branch": "a/b", "commit": "abc"}, false, "success")
	repo["build"] = 23
	call("get_build", repo, false, "success")
	call("wait_build", repo, false, "success")
	call("restart_build", repo, false, "success")
	call("stop_build", repo, false, "stop_requested")
	repo["target"] = "prod-web"
	call("promote", repo, false, "24")
	delete(repo, "target")
	repo["stage"] = 1
	repo["step"] = 2
	repo["tail"] = 1
	call("get_logs", repo, false, "REDACTED")
	call("get_repo", object{"server": api.URL, "repo": "../bad"}, true, "owner/repo")
	remote := object{"remote": "git@Git.Example:team/app.git"}
	bind := object{"remote": "ssh://git@git.example:22/team/app.git", "server": api.URL}
	call("resolve_project", remote, false, `"bound":false`)
	call("bind_project", object{"remote": remote["remote"], "server": "https://missing.invalid"}, true, "AUTH_REQUIRED")
	call("save_server", object{"remote": remote["remote"], "server": api.URL + "/team/app/42"}, false, `"pending":true`)
	call("resolve_project", remote, false, `"pending":true`)
	call("bind_project", bind, false, `"bound":true`)
	call("save_server", bind, false, `"bound":true`)
	save(api.URL, "test-key")
	call("resolve_project", object{"remote": "https://git.example/team/app"}, false, `"authenticated":true`)
	call("resolve_project", object{"remote": "ssh://git@git.example:2222/team/app.git"}, false, `"bound":false`)
	call("bind_project", object{"remote": remote["remote"], "server": "https://other.invalid"}, true, "解绑")
	call("bind_project", object{"remote": "git.example/team/missing", "server": api.URL}, true, "不匹配")
	call("resolve_project", object{"remote": "git.example/team/missing"}, false, `"bound":false`)
	call("unbind_project", remote, false, `"removed":true`)
	call("resolve_project", remote, false, `"bound":false`)
	c, e = load(file)
	if e != nil || len(c.Projects) != 0 || len(c.Servers) != 2 || c.Servers[1].Token != "test-key" {
		t.Fatal("unbind damaged config")
	}
	close(calls)
	prefix := "/api/repos/team/app/builds"
	for _, want := range []string{"GET /api/user", "GET /api/user", "GET /api/repos/team/app", "GET /api/user/repos?page=2&per_page=25", "GET " + prefix + "?page=1&per_page=25", "POST " + prefix + "?branch=a%2Fb&commit=abc", "GET " + prefix + "/23", "GET " + prefix + "/23", "POST " + prefix + "/23", "DELETE " + prefix + "/23", "POST " + prefix + "/23/promote?target=prod-web", "GET " + prefix + "/23/logs/1/2", "GET /api/repos/team/app", "GET /api/user", "GET /api/repos/team/missing"} {
		if got := <-calls; got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	if len(calls) != 0 {
		t.Fatal("unexpected request")
	}
}

func TestPrivateConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if e := configure(path, "https://ci.example", strings.NewReader("")); e == nil {
		t.Fatal("empty token")
	}
	if e := os.WriteFile(path, []byte("servers: []"), 0600); e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if e := os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := load(path); e == nil {
		t.Fatal("accepted public config")
	}
}

func TestTargets(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".drone.yml")
	if e := os.WriteFile(path, []byte("trigger: {target: {include: [web, api], exclude: [old]}}\n---\nsteps:\n  - when: {target: [web, stage]}\n"), 0600); e != nil {
		t.Fatal(e)
	}
	v, e := targets(context.Background(), pipelineFile{path})
	if e != nil || fmt.Sprint(v) != "[api stage web]" {
		t.Fatal(v, e)
	}
}
