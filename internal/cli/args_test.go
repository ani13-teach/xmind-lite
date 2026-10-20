package cli

import (
	"encoding/json"
	"testing"
)

// These tests can also be run as explicit Go files before core/server are ready.
func TestParseFlagsAnywhere(t *testing.T) {
	spec, _ := lookupSpec("add")
	p, err := parseArgs([]string{"--parent", "根ID", "文件.xmind", "--title=中文 标题", "--id", "后续ID", "--output", "新文件.xmind", "--index=0", "--dry-run"}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.positionals) != 1 || p.positionals[0] != "文件.xmind" || p.value("title") != "中文 标题" || !p.boolean("dry-run") || p.value("index") != "0" {
		t.Fatalf("unexpected parse: %#v", p)
	}
	p, err = parseArgs([]string{"--output=x.xmind", "--title=", "--parent=root", "--dry-run=false", "--", "--input.xmind"}, spec)
	if err != nil || p.value("title") != "" || !p.has("title") || p.boolean("dry-run") || p.positionals[0] != "--input.xmind" {
		t.Fatalf("terminator/empty/bool parse: %#v %v", p, err)
	}
}
func TestParseRejectsUnknownRepeatedAndIrrelevantFlags(t *testing.T) {
	cases := []struct {
		command string
		args    []string
	}{
		{"inspect", []string{"file.xmind", "--output=a"}},
		{"delete", []string{"file.xmind", "--id=x", "--title=bad"}},
		{"update", []string{"file.xmind", "--id=x", "--parent=bad"}},
		{"new", []string{"--output=a", "--output=b"}},
		{"new", []string{"--output"}},
		{"new", []string{"--output", "--overwrite"}},
		{"tree", []string{"file.xmind", "-h"}},
		{"gui", []string{"--no-browser=unknown"}},
		{"move", []string{"file.xmind", "--index=-1"}},
		{"move", []string{"file.xmind", "--index=1.2"}},
		{"move", []string{"file.xmind", "--index=999999999999999999999999"}},
	}
	for _, tc := range cases {
		spec, _ := lookupSpec(tc.command)
		if _, err := parseArgs(tc.args, spec); err == nil {
			t.Errorf("accepted %s %q", tc.command, tc.args)
		}
	}
}
func TestArgumentAlternatives(t *testing.T) {
	spec, _ := lookupSpec("get")
	for _, args := range [][]string{{"a.xmind", "id"}, {"--id=id", "a.xmind"}} {
		p, err := parseArgs(args, spec)
		if err != nil {
			t.Fatal(err)
		}
		id, err := argument(p, 1, "id", "主题 ID")
		if err != nil || id != "id" {
			t.Fatalf("alternative: %s %v", id, err)
		}
	}
	for _, args := range [][]string{{"a.xmind"}, {"a.xmind", "id", "--id=id"}, {"a.xmind", "--id="}} {
		p, err := parseArgs(args, spec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := argument(p, 1, "id", "主题 ID"); err == nil {
			t.Fatalf("accepted conflicting/missing ID: %q", args)
		}
	}
}
func TestMachineHelpSelfContained(t *testing.T) {
	data, err := json.Marshal(machineHelp(""))
	if err != nil {
		t.Fatal(err)
	}
	var help struct {
		Commands        []CommandSpec              `json:"commands"`
		OperationSchema map[string]json.RawMessage `json:"operationSchema"`
		ExitCodes       map[string]string          `json:"exitCodes"`
	}
	if err := json.Unmarshal(data, &help); err != nil {
		t.Fatal(err)
	}
	if len(help.Commands) != 14 || len(help.ExitCodes) != 7 || len(help.OperationSchema["operations"]) == 0 {
		t.Fatal("discovery incomplete")
	}
	names := map[string]bool{}
	for _, s := range help.Commands {
		if names[s.Name] {
			t.Fatal("duplicate command")
		}
		names[s.Name] = true
		if s.Description == "" || s.Result == "" || len(s.Examples) == 0 || s.Arguments == nil || s.Flags == nil {
			t.Errorf("incomplete command %s", s.Name)
		}
		flags := map[string]bool{}
		for _, f := range s.Flags {
			if flags[f.Name] || f.Description == "" {
				t.Errorf("bad flag %s/%s", s.Name, f.Name)
			}
			flags[f.Name] = true
			if f.Type != "string" && f.Type != "boolean" && f.Type != "integer" {
				t.Errorf("bad type %s", f.Type)
			}
		}
	}
}
