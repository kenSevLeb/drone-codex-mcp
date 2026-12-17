package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type instance struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}
type config struct {
	Servers  []instance `yaml:"servers"`
	Projects []binding  `yaml:"projects,omitempty"`
}

func normalize(raw string) (string, error) {
	u, e := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("server 必须是 http(s)://主机[:端口]")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func load(path string) (config, error) {
	var c config
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	if !privateMode(info) {
		return c, fmt.Errorf("配置必须是私有普通文件，请检查 %s 并设置权限 0600", path)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return c, e
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return c, errors.New("配置文件格式错误")
	}
	seen := map[string]bool{}
	for i, s := range c.Servers {
		u, e := normalize(s.URL)
		if e != nil {
			return c, e
		}
		if seen[u] {
			return c, errors.New("配置含重复实例")
		}
		seen[u] = true
		c.Servers[i].URL = u
	}
	remotes := map[string]bool{}
	for i, p := range c.Projects {
		key, repo, err := parseRemote(p.Remote)
		server, serverErr := normalize(p.Server)
		if err != nil || serverErr != nil || p.Repo != repo || remotes[key] {
			return c, errors.New("项目绑定无效或重复，请检查 projects")
		}
		remotes[key] = true
		c.Projects[i] = binding{Remote: key, Server: server, Repo: repo, Pending: p.Pending}
	}
	return c, nil
}

// configure is a local CLI operation. Tokens never pass through MCP arguments.
func configure(path, raw string, in io.Reader) error {
	return importToken(path, raw, in, false)
}

func importToken(path, raw string, in io.Reader, verify bool) error {
	u, e := normalize(raw)
	if e != nil {
		return e
	}
	data, e := io.ReadAll(io.LimitReader(in, 8193))
	token := strings.TrimSpace(string(data))
	if e != nil || len(data) > 8192 || token == "" || strings.ContainsAny(token, " \r\n\t") {
		return errors.New("请从标准输入提供单个有效 Token")
	}
	var previous instance
	if verify {
		c, err := load(path)
		if err != nil {
			return err
		}
		found := false
		for _, s := range c.Servers {
			if s.URL == u {
				previous = s
				found = true
				break
			}
		}
		if !found {
			return errors.New("请先保存用户指定的实例地址")
		}
		candidate := instance{URL: u, Token: token}
		v, err := candidate.request(context.Background(), "GET", "user", nil)
		if err != nil {
			return fmt.Errorf("验证未通过，原配置未改变: %w", err)
		}
		user, _ := v.(object)
		login, _ := user["login"].(string)
		if strings.TrimSpace(login) == "" {
			return errors.New("账号响应无效，未保存 Token")
		}
	}
	return updateConfig(path, func(c *config) error {
		i := 0
		for i < len(c.Servers) && c.Servers[i].URL != u {
			i++
		}
		if verify && (i == len(c.Servers) || c.Servers[i] != previous) {
			return errors.New("验证期间实例配置已变更，未覆盖")
		}
		if i == len(c.Servers) {
			c.Servers = append(c.Servers, instance{URL: u})
		}
		c.Servers[i].Token = token
		return nil
	})
}

func updateConfig(path string, edit func(*config) error) error {
	var e error
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	lock, e := os.OpenFile(path+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("无法锁定配置: %w", e)
	}
	defer os.Remove(lock.Name())
	lock.Close()
	c, e := load(path)
	if e != nil {
		return e
	}
	if e = edit(&c); e != nil {
		return e
	}
	b, e := yaml.Marshal(c)
	if e != nil {
		return errors.New("配置编码失败")
	}
	f, e := os.CreateTemp(dir, ".config-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = protectFile(f.Name()); e != nil {
		f.Close()
		return e
	}
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
