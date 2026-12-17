// Package install registers the running binary for the current Codex user.
package install

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type registration struct {
	Name      string
	Enabled   bool
	Transport struct {
		Command string
		Args    []string
	}
}

func registered(binary string) (bool, error) {
	out, err := exec.Command("codex", "mcp", "list", "--json").Output()
	if err != nil {
		return false, fmt.Errorf("无法读取 Codex MCP 列表，请检查 codex mcp list: %w", err)
	}
	var entries []registration
	if err = json.Unmarshal(out, &entries); err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Name != "drone" {
			continue
		}
		if entry.Transport.Command != binary || len(entry.Transport.Args) != 0 || !entry.Enabled {
			return false, errors.New("已有其他或禁用的 drone 注册，未覆盖。请用 codex mcp get drone 检查")
		}
		return true, nil
	}
	return false, nil
}

func verify(binary string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := mcp.NewClient(&mcp.Implementation{Name: "installer", Version: "1"}, nil)
	session, err := c.Connect(ctx, &mcp.CommandTransport{Command: exec.CommandContext(ctx, binary)}, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	needed := map[string]bool{"drone_list_servers": true, "drone_whoami": true, "drone_promote": true}
	for _, t := range list.Tools {
		delete(needed, t.Name)
	}
	if len(needed) > 0 {
		return errors.New("MCP 工具列表不完整")
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "drone_list_servers", Arguments: struct{}{}})
	if err != nil {
		return err
	}
	if res.IsError {
		return errors.New("配置读取失败，请检查 ~/.drone-mcp/config.yaml 格式与权限")
	}
	fmt.Printf("STDIO 验证成功，共 %d 个工具。\n", len(list.Tools))
	return nil
}

func Run(data []byte) error {
	if _, err := exec.LookPath("codex"); err != nil {
		return errors.New("请先安装 Codex CLI 并加入 PATH")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	ch := os.Getenv("CODEX_HOME")
	if ch == "" {
		ch = filepath.Join(home, ".codex")
	}
	if !filepath.IsAbs(ch) || !filepath.IsAbs(home) {
		return errors.New("用户目录和 CODEX_HOME 必须为绝对路径")
	}
	base := filepath.Join(home, ".drone-mcp")
	binDir := filepath.Join(base, "bin")
	bin := filepath.Join(binDir, "drone-mcp")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	skill := filepath.Join(ch, "skills", "drone")
	exists, err := registered(bin)
	if err != nil {
		return err
	}
	marker := filepath.Join(skill, ".drone-mcp-managed")
	const owner = "drone-mcp installer v1\n"
	if info, e := os.Lstat(skill); e == nil {
		content, _ := os.ReadFile(marker)
		if !info.IsDir() || string(content) != owner {
			return fmt.Errorf("已有非本安装器管理的 Skill，未覆盖 %s", skill)
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if err = os.MkdirAll(binDir, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(binDir, ".build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	tmp := filepath.Join(stage, filepath.Base(bin))
	src, err := os.Executable()
	if err != nil {
		return err
	}
	if err = copyExecutable(src, tmp); err != nil {
		return err
	}
	if err = verify(tmp); err != nil {
		return err
	}
	if err = os.MkdirAll(skill, 0755); err != nil {
		return err
	}
	if err = replace(marker, []byte(owner)); err != nil {
		return err
	}
	if err = replace(filepath.Join(skill, "SKILL.md"), data); err != nil {
		return err
	}
	if err = os.Rename(tmp, bin); err != nil {
		return err
	}
	if !exists {
		cmd := exec.Command("codex", "mcp", "add", "drone", "--", bin)
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			return err
		}
	}
	ok, err := registered(bin)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("注册后未找到 drone MCP")
	}
	fmt.Printf("已安装 %s\nSkill %s\n请新开 Codex 会话。首次连接请配置个人 Drone Token。\n", bin, skill)
	return nil
}

func replace(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".install-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
