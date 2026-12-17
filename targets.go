package main

import (
	"context"
	"errors"
	"gopkg.in/yaml.v3"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type pipelineFile struct {
	Path string `json:"path" jsonschema:"本地 .drone.yml 或 .drone.yaml 绝对路径"`
}
type condition struct {
	Target yaml.Node `yaml:"target"`
}

func targets(ctx context.Context, a pipelineFile) (any, error) {
	base := filepath.Base(a.Path)
	if !filepath.IsAbs(a.Path) || (base != ".drone.yml" && base != ".drone.yaml") {
		return nil, errors.New("请指定 .drone.yml 或 .drone.yaml 绝对路径")
	}
	info, e := os.Lstat(a.Path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return nil, errors.New("流水线必须是 2 MiB 以内的普通文件")
	}
	f, e := os.Open(a.Path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	names := map[string]bool{}
	for {
		var doc struct {
			Trigger condition
			Steps   []struct{ When condition }
		}
		e = d.Decode(&doc)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("无法解析 Drone YAML")
		}
		collect(doc.Trigger.Target, names)
		for _, s := range doc.Steps {
			collect(s.When.Target, names)
		}
	}
	out := []string{}
	for k := range names {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}
func collect(n yaml.Node, names map[string]bool) {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == "include" {
				collect(*n.Content[i+1], names)
			}
		}
	case yaml.SequenceNode:
		for _, v := range n.Content {
			collect(*v, names)
		}
	case yaml.ScalarNode:
		if n.Value != "" && !strings.ContainsAny(n.Value, "*$?[]") {
			names[n.Value] = true
		}
	}
}
