package main

import (
	"context"
	"drone-mcp/internal/install"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Server struct {
	URL string `json:"server" jsonschema:"使用项目绑定或用户指定的 Drone 实例完整地址"`
}
type Repo struct {
	Server
	Name string `json:"repo" jsonschema:"owner/repo"`
}
type Build struct {
	Repo
	Number int `json:"build" jsonschema:"构建编号 number，非 id"`
}
type Pagination struct {
	Page int `json:"page,omitempty"`
	Size int `json:"per_page,omitempty"`
}
type repos struct {
	Server
	Pagination
}
type builds struct {
	Repo
	Pagination
}
type logs struct {
	Build
	Stage int `json:"stage"`
	Step  int `json:"step"`
	Tail  int `json:"tail,omitempty"`
}
type create struct {
	Repo
	Branch string `json:"branch"`
	Commit string `json:"commit,omitempty"`
}
type promote struct {
	Build
	Target string `json:"target"`
}
type wait struct {
	Build
	Seconds int `json:"timeout_seconds,omitempty"`
}

func (a Server) address() string { return a.URL }
func (a Server) validate() error { return nil }
func (a Repo) validate() error {
	owner, name, _ := strings.Cut(a.Name, "/")
	if !repoPattern.MatchString(a.Name) || owner == "." || owner == ".." || name == "." || name == ".." {
		return errors.New("repo 应为 owner/repo")
	}
	return nil
}
func (a Build) validate() error {
	if a.Number <= 0 {
		return errors.New("build 应为正数")
	}
	return a.Repo.validate()
}
func (a Repo) path() string       { return "repos/" + a.Name }
func (a Build) buildPath() string { return a.path() + "/builds/" + strconv.Itoa(a.Number) }
func (p Pagination) list(ctx context.Context, s instance, path string) (any, error) {
	if p.Page == 0 {
		p.Page = 1
	}
	if p.Size == 0 {
		p.Size = 25
	}
	if p.Page < 1 || p.Size < 1 || p.Size > 100 {
		return nil, errors.New("page 从 1 开始，per_page 范围为 1 到 100")
	}
	return s.request(ctx, "GET", path, url.Values{"page": {strconv.Itoa(p.Page)}, "per_page": {strconv.Itoa(p.Size)}})
}

type service struct {
	server *mcp.Server
	file   string
}
type input interface {
	address() string
	validate() error
}

func register[T input](m service, name, desc string, read bool, run func(context.Context, instance, T) (any, error)) {
	add(m.server, name, desc, read, func(ctx context.Context, a T) (any, error) {
		if e := a.validate(); e != nil {
			return nil, e
		}
		u, e := normalize(a.address())
		if e != nil {
			return nil, e
		}
		c, e := load(m.file)
		if e != nil {
			return nil, e
		}
		for _, s := range c.Servers {
			if s.URL == u && s.Token != "" {
				v, e := run(ctx, s, a)
				if e != nil {
					return nil, e
				}
				return clean(v, s.Token), nil
			}
		}
		return nil, auth(u)
	})
}

func add[T any](s *mcp.Server, name, desc string, read bool, run func(context.Context, T) (any, error)) {
	tool := &mcp.Tool{Name: "drone_" + name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: read}}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, a T) (*mcp.CallToolResult, any, error) {
		v, e := run(ctx, a)
		if e != nil {
			return nil, nil, e
		}
		b, e := json.Marshal(v)
		if e != nil {
			return nil, nil, e
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})
}

func newServer(file string) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "drone-mcp", Version: "0.3.0"}, nil)
	m := service{srv, file}
	m.projectTools()
	add(srv, "list_servers", "列出本地实例地址和凭据配置状态，不联网", true, func(ctx context.Context, _ struct{}) (any, error) {
		c, e := load(file)
		out := []object{}
		for _, s := range c.Servers {
			out = append(out, object{"server": s.URL, "configured": s.Token != ""})
		}
		return out, e
	})
	add(srv, "list_targets", "解析本地 .drone.yml 的静态发布目标，仅供参考", true, targets)
	register(m, "whoami", "验证实例 Token 并返回当前用户", true, func(ctx context.Context, s instance, a Server) (any, error) {
		v, e := s.request(ctx, "GET", "user", nil)
		if e != nil {
			return nil, e
		}
		u, _ := v.(object)
		if u["login"] == nil {
			return nil, errors.New("无效的 Drone 用户响应")
		}
		return object{"id": u["id"], "login": u["login"], "admin": u["admin"]}, nil
	})
	register(m, "list_repos", "分页查询当前用户的仓库", true, func(ctx context.Context, s instance, a repos) (any, error) {
		return a.Pagination.list(ctx, s, "user/repos")
	})
	register(m, "get_repo", "查询仓库详情", true, func(ctx context.Context, s instance, a Repo) (any, error) {
		return s.request(ctx, "GET", a.path(), nil)
	})
	register(m, "list_builds", "分页查询构建历史", true, func(ctx context.Context, s instance, a builds) (any, error) {
		return a.Pagination.list(ctx, s, a.path()+"/builds")
	})
	register(m, "get_build", "查看构建、阶段和步骤", true, func(ctx context.Context, s instance, a Build) (any, error) {
		return s.request(ctx, "GET", a.buildPath(), nil)
	})
	register(m, "wait_build", "等待构建结束，默认 30 秒，最长 45 秒。timed_out 时可继续查询", true, func(ctx context.Context, s instance, a wait) (any, error) {
		return s.wait(ctx, a.buildPath(), a.Seconds)
	})
	register(m, "get_logs", "按 stage 和 step 编号读取日志，默认末尾 200 条，最多 1000 条", true, func(ctx context.Context, s instance, a logs) (any, error) {
		if a.Tail == 0 {
			a.Tail = 200
		}
		if a.Step < 1 || a.Stage < 1 || a.Tail < 1 || a.Tail > 1000 {
			return nil, errors.New("检查 stage、step 和 tail 范围")
		}
		v, e := s.request(ctx, "GET", fmt.Sprintf("%s/logs/%d/%d", a.buildPath(), a.Stage, a.Step), nil)
		if lines, ok := v.([]any); ok && len(lines) > a.Tail {
			v = lines[len(lines)-a.Tail:]
		}
		return v, e
	})
	register(m, "create_build", "创建分支构建，可能触发部署，须有用户明确授权", false, func(ctx context.Context, s instance, a create) (any, error) {
		if strings.TrimSpace(a.Branch) == "" {
			return nil, errors.New("需要 branch")
		}
		q := url.Values{"branch": {a.Branch}}
		if a.Commit != "" {
			q.Set("commit", a.Commit)
		}
		return s.request(ctx, "POST", a.path()+"/builds", q)
	})
	register(m, "restart_build", "重跑指定构建，可能重新部署，须有用户明确授权", false, func(ctx context.Context, s instance, a Build) (any, error) {
		return s.request(ctx, "POST", a.buildPath(), nil)
	})
	register(m, "stop_build", "停止指定构建，须有用户明确授权", false, func(ctx context.Context, s instance, a Build) (any, error) {
		return s.request(ctx, "DELETE", a.buildPath(), nil)
	})
	register(m, "promote", "发布指定构建到 target，须有用户明确授权并核对提交和环境", false, func(ctx context.Context, s instance, a promote) (any, error) {
		if strings.TrimSpace(a.Target) == "" {
			return nil, errors.New("需要 target")
		}
		return s.request(ctx, "POST", a.buildPath()+"/promote", url.Values{"target": {a.Target}})
	})
	return srv
}

//go:embed skills/drone/SKILL.md
var skillData []byte

func main() {
	if len(os.Args) == 2 && os.Args[1] == "remote" {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 8193))
		if err != nil || len(raw) > 8192 {
			log.Fatal(badRemote)
		}
		key, _, err := parseRemote(string(raw))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(key)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "install" {
		if err := install.Run(skillData); err != nil {
			log.Fatal(err)
		}
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		log.Fatal(e)
	}
	file := filepath.Join(home, ".drone-mcp", "config.yaml")
	if len(os.Args) > 1 {
		if len(os.Args) == 3 && os.Args[1] == "configure-verified" {
			if e = importToken(file, os.Args[2], os.Stdin, true); e != nil {
				log.Fatal(e)
			}
			fmt.Println("账号验证成功，Token 已保存")
			return
		}
		if len(os.Args) != 3 || os.Args[1] != "configure" {
			log.Fatal("用法: drone-mcp install、drone-mcp remote 或 drone-mcp configure[-verified] <server> 从 stdin 读取 Token")
		}
		if e = configure(file, os.Args[2], os.Stdin); e != nil {
			log.Fatal(e)
		}
		return
	}
	if e = newServer(file).Run(context.Background(), &mcp.StdioTransport{}); e != nil {
		log.Fatal(e)
	}
}
