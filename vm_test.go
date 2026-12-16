package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func TestSubscriptionUserAgent(t *testing.T) {
	vm := &OverwriteVm{goja.New()}
	_, err := vm.RunString(`
		function main(params) {
			const header = {Authorization: ["test"]};
			params["proxy-providers"] = {
				plain: {type: "http"},
				auth: {type: "http", header},
				custom: {type: "http", header: {"user-agent": ["custom"]}},
				local: {type: "file"}
			};
			params["rule-providers"] = {rules: {type: "http", header}};
			return params;
		}
	`)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := vm.Main(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(group, name string, want map[string]any) {
		t.Helper()
		provider := cfg[group].(map[string]any)[name].(map[string]any)
		got, _ := provider["header"].(map[string]any)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s header = %v, want %v", name, got, want)
		}
	}
	ua := []string{"mihomo/" + strings.TrimPrefix(MihomoVersion, "v")}
	check("proxy-providers", "plain", map[string]any{"User-Agent": ua})
	check("proxy-providers", "auth", map[string]any{"User-Agent": ua, "Authorization": []any{"test"}})
	check("proxy-providers", "custom", map[string]any{"user-agent": []any{"custom"}})
	check("proxy-providers", "local", nil)
	check("rule-providers", "rules", map[string]any{"Authorization": []any{"test"}})

	cfg, err = vm.Main(map[string]any{"global-ua": "custom-global"})
	if err != nil {
		t.Fatal(err)
	}
	check("proxy-providers", "plain", nil)
}
