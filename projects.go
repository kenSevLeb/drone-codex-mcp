package main

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type binding struct {
	Pending bool   `yaml:"pending,omitempty" json:"pending,omitempty"`
	Remote  string `yaml:"remote" json:"remote"`
	Server  string `yaml:"server" json:"server"`
	Repo    string `yaml:"repo" json:"repo"`
}
type projectInput struct {
	Remote string `json:"remote" jsonschema:"Git origin 地址，先移除凭据、查询参数和片段"`
}
type bindInput struct {
	projectInput
	Server string `json:"server" jsonschema:"用户指定的 Drone 实例完整地址"`
	Repo   string `json:"repo,omitempty" jsonschema:"可选，必须与 Git Remote 中的 owner/repo 一致"`
}

var scpRemote = regexp.MustCompile(`^(?:[^/@:]+@)?(\[[^\]]+\]|[^/:@]+):([^/]+/[^/]+)$`)
var badRemote = errors.New("需要有效 Git Remote，格式为 HTTPS、SSH、git@host:owner/repo.git 或 host[:port]/owner/repo")

// Canonical keys retain non-default ports and case-sensitive repository paths.
func parseRemote(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		if parts := scpRemote.FindStringSubmatch(raw); parts != nil {
			raw = "ssh://" + parts[1] + "/" + parts[2]
		} else {
			raw = "gitkey://" + raw
		}
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.RawPath != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", "", badRemote
	}
	defaults := map[string]string{"http": "80", "https": "443", "ssh": "22", "git": "9418", "gitkey": ""}
	standard, ok := defaults[u.Scheme]
	if !ok {
		return "", "", badRemote
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && port != standard {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", "", badRemote
		}
		host = net.JoinHostPort(strings.ToLower(u.Hostname()), strconv.Itoa(n))
	}
	repo := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), ".git")
	if (Repo{Name: repo}).validate() != nil || strings.HasSuffix(repo, ".git") {
		return "", "", badRemote
	}
	return host + "/" + repo, repo, nil
}

func (c config) find(key string) (binding, int) {
	for i, p := range c.Projects {
		if p.Remote == key {
			return p, i
		}
	}
	return binding{}, -1
}
func (c config) instanceFor(server string) instance {
	for _, s := range c.Servers {
		if s.URL == server {
			return s
		}
	}
	return instance{URL: server}
}

type saveServerInput struct {
	Server string `json:"server" jsonschema:"用户提供的 Drone 首页或构建页完整链接"`
	Remote string `json:"remote,omitempty" jsonschema:"可选，记录尚未完成验证的项目，便于下次继续"`
}

func (m service) saveServer(_ context.Context, a saveServerInput) (any, error) {
	// Accept the build page users already have open, but store only its origin.
	page, err := url.Parse(strings.TrimSpace(a.Server))
	if err != nil || page.User != nil || page.Hostname() == "" || page.RawQuery != "" || page.ForceQuery || page.Fragment != "" || strings.HasSuffix(page.Host, ":") {
		return nil, errors.New("请发 Drone 首页或构建页的完整链接，不含账号、密码或查询参数")
	}
	if page.Port() != "" {
		n, e := strconv.Atoi(page.Port())
		if e != nil || n < 1 || n > 65535 {
			return nil, errors.New("地址端口无效，请重新复制 Drone 首页地址")
		}
	}
	server, err := normalize(page.Scheme + "://" + page.Host)
	if err != nil {
		return nil, err
	}
	p := binding{Server: server, Pending: true}
	if a.Remote != "" {
		p.Remote, p.Repo, err = parseRemote(a.Remote)
		if err != nil {
			return nil, err
		}
	}
	result := object{"server": server, "account_url": server + "/account"}
	err = updateConfig(m.file, func(c *config) error {
		if p.Remote != "" {
			old, i := c.find(p.Remote)
			if i < 0 {
				c.Projects = append(c.Projects, p)
			} else {
				if old.Server != server {
					return errors.New("该项目已记录其他实例，改地址前请先确认并解绑")
				}
				p = old
			}
			result["pending"] = p.Pending
			result["bound"] = !p.Pending
		}
		for _, s := range c.Servers {
			if s.URL == server {
				result["configured"] = s.Token != ""
				return nil
			}
		}
		c.Servers = append(c.Servers, instance{URL: server})
		result["configured"] = false
		return nil
	})
	return result, err
}

func (m service) projectTools() {
	add(m.server, "save_server", "用户要求配置 Drone 并提供地址后立即调用，不联网。可传 remote 以便登录后继续；验证仓库前不能用于发布", false, m.saveServer)
	add(m.server, "resolve_project", "按 Git Remote 查询绑定。pending 时继续验证，无记录才询问用户地址", true, m.resolve)
	add(m.server, "bind_project", "向用户指定的实例验证仓库并保存本地绑定。改绑前须先解绑", false, m.bind)
	add(m.server, "unbind_project", "按 Git Remote 删除本地项目绑定，保留实例和 Token", false, m.unbind)
}

func (m service) resolve(ctx context.Context, a projectInput) (any, error) {
	key, repo, e := parseRemote(a.Remote)
	if e != nil {
		return nil, e
	}
	c, e := load(m.file)
	if e != nil {
		return nil, e
	}
	p, i := c.find(key)
	if i < 0 {
		return object{"bound": false, "remote": key, "repo": repo, "message": "请用户输入该项目的 Drone 实例地址，勿猜测或尝试其他实例。"}, nil
	}
	s := c.instanceFor(p.Server)
	if p.Pending {
		return object{"bound": false, "pending": true, "server": p.Server, "remote": key, "repo": repo, "configured": s.Token != "", "account_url": p.Server + "/account", "message": "已保存地址，请继续验证凭据和仓库，不可直接发布。"}, nil
	}
	out := object{"bound": true, "remote": key, "repo": repo, "server": p.Server, "configured": s.Token != ""}
	if s.Token == "" {
		out["authenticated"] = false
		out["account_url"] = p.Server + "/account"
		return out, nil
	}
	// Only the already bound instance receives a request.
	v, e := s.request(ctx, "GET", "user", nil)
	if e != nil {
		return nil, e
	}
	user, _ := v.(object)
	login, _ := user["login"].(string)
	if login == "" {
		return nil, errors.New("无效的 Drone 用户响应")
	}
	out["authenticated"] = true
	return out, nil
}

func (m service) bind(ctx context.Context, a bindInput) (any, error) {
	key, repo, e := parseRemote(a.Remote)
	if e != nil {
		return nil, e
	}
	if a.Repo != "" && a.Repo != repo {
		return nil, errors.New("repo 与 Git Remote 不匹配")
	}
	server, e := normalize(a.Server)
	if e != nil {
		return nil, e
	}
	c, e := load(m.file)
	if e != nil {
		return nil, e
	}
	p := binding{Remote: key, Server: server, Repo: repo}
	original, idx := c.find(key)
	if idx >= 0 && original.Server != server {
		return nil, errors.New("该项目已绑定其他实例，请先确认并解绑")
	}
	s := c.instanceFor(server)
	if s.Token == "" {
		return nil, auth(server)
	}
	v, e := s.request(ctx, "GET", "repos/"+repo, nil)
	if e != nil {
		return nil, e
	}
	data, _ := v.(object)
	slug, _ := data["slug"].(string)
	if slug == "" {
		ns, _ := data["namespace"].(string)
		name, _ := data["name"].(string)
		slug = ns + "/" + name
	}
	if slug != repo {
		return nil, errors.New("Drone 返回的仓库与 Git Remote 不匹配，未绑定")
	}
	e = updateConfig(m.file, func(latest *config) error {
		if latest.instanceFor(server) != s {
			return errors.New("实例凭据已变更，请重新验证")
		}
		old, i := latest.find(key)
		if old != original {
			return errors.New("绑定已变化，请重新查询")
		}
		if i >= 0 {
			latest.Projects[i] = p
			return nil
		}
		latest.Projects = append(latest.Projects, p)
		return nil
	})
	if e != nil {
		return nil, e
	}
	return object{"bound": true, "remote": key, "server": server, "repo": repo}, nil
}

func (m service) unbind(_ context.Context, a projectInput) (any, error) {
	key, _, e := parseRemote(a.Remote)
	if e != nil {
		return nil, e
	}
	removed := false
	e = updateConfig(m.file, func(c *config) error {
		if _, i := c.find(key); i >= 0 {
			c.Projects = append(c.Projects[:i], c.Projects[i+1:]...)
			removed = true
		}
		return nil
	})
	return object{"bound": false, "remote": key, "removed": removed}, e
}
