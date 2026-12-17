package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type object = map[string]any

var httpClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var repoPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
var secret = regexp.MustCompile(`(?i)(bearer|token|password|secret|authorization(?:[ :=]+(?:bearer|basic))?|api[_-]?key)([ :=\t"']+)[^\s"',;]+`)

func auth(u string) error {
	b, _ := json.Marshal(object{"code": "AUTH_REQUIRED", "account_url": u + "/account", "message": "按 Drone Skill 先保存用户指定的地址。获得授权后使用账号页自带的复制按钮并在本机验证导入，勿在对话中传递 Token。"})
	return errors.New(string(b))
}

func (s instance) request(ctx context.Context, method, path string, q url.Values) (any, error) {
	endpoint := s.URL + "/api/" + path
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if e != nil {
		return nil, errors.New("请求参数无效")
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	resp, e := httpClient.Do(req)
	if e != nil {
		return nil, errors.New("Drone 请求失败或超时，写操作请先核对状态，勿自动重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return nil, auth(s.URL)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Drone HTTP %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	const max = 16 << 20
	b, e := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if e != nil || len(b) > max {
		return nil, errors.New("响应读取失败或超过 16 MiB")
	}
	if len(b) == 0 && method == "DELETE" {
		return object{"stop_requested": true}, nil
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil, errors.New("Drone 返回了无效 JSON")
	}
	return v, nil
}

func clean(v any, token string) any {
	switch x := v.(type) {
	case object:
		for k, a := range x {
			switch strings.ToLower(k) {
			case "token", "access_token", "refresh_token", "password", "secret", "authorization", "params", "environ", "config", "signer", "hash", "webhook_secret":
				delete(x, k)
			default:
				x[k] = clean(a, token)
			}
		}
	case []any:
		for i, a := range x {
			x[i] = clean(a, token)
		}
	case string:
		return secret.ReplaceAllString(strings.ReplaceAll(x, token, "[REDACTED]"), "${1}${2}[REDACTED]")
	}
	return v
}

func (s instance) wait(ctx context.Context, path string, seconds int) (any, error) {
	if seconds == 0 {
		seconds = 30
	}
	if seconds < 1 || seconds > 45 {
		return nil, errors.New("timeout_seconds 应为 1 到 45")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	var last any
	for {
		v, e := s.request(ctx, "GET", path, nil)
		if e != nil {
			if ctx.Err() == context.DeadlineExceeded && last != nil {
				return object{"timed_out": true, "build": last}, nil
			}
			return nil, e
		}
		b, _ := v.(object)
		switch b["status"] {
		case "success", "failure", "error", "killed", "declined", "skipped", "canceled", "cancelled":
			return v, nil
		case "pending", "running", "waiting", "blocked", "passing", "failing":
			last = v
		default:
			return nil, errors.New("未知构建状态，请查询详情")
		}
		select {
		case <-ctx.Done():
			return object{"timed_out": true, "build": last}, nil
		case <-time.After(3 * time.Second):
		}
	}
}
