package agent

import (
	"encoding/json"
	"testing"
)

func TestParseToolCallDSMLVariants(t *testing.T) {
	// Variant 1: exact format from DeepSeek response in screenshot
	dsml1 := `< | DSML | calls>
< | DSML | invoke name="read_project_config">
< | DSML | parameter name="arguments" string="false">{}</ | DSML | parameter>
</ | DSML | invoke>
</ | DSML | calls>`

	tc1 := parseToolCall(dsml1)
	if tc1 == nil {
		t.Fatal("failed to parse spaced DSML tool call")
	}
	if tc1.Name != "read_project_config" {
		t.Fatalf("expected read_project_config, got %q", tc1.Name)
	}
	if string(tc1.Arguments) != "{}" {
		t.Fatalf("expected {}, got %s", string(tc1.Arguments))
	}
	if stripped := stripToolCallTags("先看下配置\n" + dsml1); stripped != "先看下配置" {
		t.Fatalf("unexpected stripped text: %q", stripped)
	}

	// Variant 2: fullwidth pipes + individual named parameters
	dsml2 := `<｜DSML｜function_calls>
<｜DSML｜invoke name="add_character">
<｜DSML｜parameter name="name" string="true">许安</｜DSML｜parameter>
<｜DSML｜parameter name="age" string="false">22</｜DSML｜parameter>
</｜DSML｜invoke>
</｜DSML｜function_calls>`

	tc2 := parseToolCall(dsml2)
	if tc2 == nil {
		t.Fatal("failed to parse fullwidth DSML tool call")
	}
	if tc2.Name != "add_character" {
		t.Fatalf("expected add_character, got %q", tc2.Name)
	}
	var args map[string]any
	if err := json.Unmarshal(tc2.Arguments, &args); err != nil {
		t.Fatalf("unmarshal args failed: %v", err)
	}
	if args["name"] != "许安" || args["age"] != float64(22) {
		t.Fatalf("unexpected args: %#v", args)
	}

	// Variant 3: double pipes + mixed </tool_call> closing tag (from real DeepSeek output)
	dsml3 := "< | | DSML | | calls>\n< | | DSML | | invoke name=\"read_characters\">\n</tool_call>"
	tc3 := parseToolCall(dsml3)
	if tc3 == nil {
		t.Fatal("failed to parse double-pipe hybrid DSML tool call")
	}
	if tc3.Name != "read_characters" {
		t.Fatalf("expected read_characters, got %q", tc3.Name)
	}
	if stripped := stripToolCallTags(dsml3); stripped != "" {
		t.Fatalf("expected empty stripped text, got %q", stripped)
	}
}
