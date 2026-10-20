// Package cli provides the JSON command interface for XMind Lite.
package cli

import (
	"fmt"
	"strconv"
	"strings"
)

type FlagSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
	Default     any    `json:"default,omitempty"`
}
type ArgumentSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
	Alternative string `json:"alternative,omitempty"`
}
type CommandSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Arguments   []ArgumentSpec `json:"arguments"`
	Flags       []FlagSpec     `json:"flags"`
	Constraints []string       `json:"constraints"`
	Examples    []string       `json:"examples"`
	Result      string         `json:"result"`
}
type parsedArgs struct {
	values      map[string]string
	positionals []string
}

func (p parsedArgs) has(name string) bool     { _, ok := p.values[name]; return ok }
func (p parsedArgs) value(name string) string { return p.values[name] }
func (p parsedArgs) boolean(name string) bool { return p.values[name] == "true" }

// parseArgs deliberately does not use flag.FlagSet: Go's flag package stops at
// the first positional argument, whereas agents commonly put flags after files.
func parseArgs(args []string, spec CommandSpec) (parsedArgs, error) {
	p := parsedArgs{values: map[string]string{}}
	allowed := map[string]FlagSpec{}
	for _, f := range spec.Flags {
		allowed[f.Name] = f
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			p.positionals = append(p.positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			p.positionals = append(p.positionals, arg)
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			return p, fmt.Errorf("不支持参数 %q；请用 help %s --json 查看允许的参数", arg, spec.Name)
		}
		name, value, equal := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		f, ok := allowed[name]
		if !ok {
			return p, fmt.Errorf("命令 %s 不接受 --%s", spec.Name, name)
		}
		if p.has(name) {
			return p, fmt.Errorf("--%s 不可重复", name)
		}
		if f.Type == "boolean" {
			if !equal {
				value = "true"
			}
			if value != "true" && value != "false" {
				return p, fmt.Errorf("--%s 只能是 true 或 false", name)
			}
		} else {
			if !equal {
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
					return p, fmt.Errorf("--%s 缺少值", name)
				}
				i++
				value = args[i]
			}
			if f.Type == "integer" {
				n, err := strconv.Atoi(value)
				if err != nil || n < 0 {
					return p, fmt.Errorf("--%s 必须是非负整数", name)
				}
			}
		}
		p.values[name] = value
	}
	return p, nil
}

func argument(p parsedArgs, at int, flag string, label string) (string, error) {
	if len(p.positionals) > at {
		if p.has(flag) {
			return "", fmt.Errorf("%s 不能同时用位置参数与 --%s 指定", label, flag)
		}
		if p.positionals[at] == "" {
			return "", fmt.Errorf("%s 不可为空", label)
		}
		return p.positionals[at], nil
	}
	if !p.has(flag) || p.value(flag) == "" {
		return "", fmt.Errorf("缺少%s（或 --%s）", label, flag)
	}
	return p.value(flag), nil
}
func requireValue(p parsedArgs, name string) error {
	if !p.has(name) || p.value(name) == "" {
		return fmt.Errorf("必须指定非空的 --%s", name)
	}
	return nil
}
