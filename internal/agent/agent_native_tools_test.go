package agent

import (
	"encoding/json"
	"strings"
	"testing"
	"worldsim/internal/config"
	"worldsim/internal/story"
)

func TestIsGeminiProviderAndToolSchemas(t *testing.T) {
	if !isGeminiProvider(&config.APIConfig{BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Model: "gemini-4-hydrogen"}) {
		t.Fatal("expected googleapis.com / gemini model to be recognized as Gemini provider")
	}
	if isGeminiProvider(&config.APIConfig{BaseURL: "https://api.deepseek.com", Model: "deepseek-chat"}) {
		t.Fatal("did not expect deepseek provider to be recognized as Gemini")
	}

	schemas := buildLLMToolSchemas(getBuiltinTools())
	if len(schemas) != len(getBuiltinTools()) || len(schemas) == 0 {
		t.Fatalf("unexpected schema count: got %d, want %d", len(schemas), len(getBuiltinTools()))
	}
	for _, s := range schemas {
		if s.Type != "function" || s.Function.Name == "" {
			t.Fatalf("invalid tool schema header: %+v", s)
		}
		var obj map[string]any
		if err := json.Unmarshal(s.Function.Parameters, &obj); err != nil {
			t.Fatalf("invalid parameters JSON for %s: %v", s.Function.Name, err)
		}
		if obj["type"] != "object" {
			t.Fatalf("expected parameters type=object for %s, got %v", s.Function.Name, obj["type"])
		}
	}
}

func TestBuildAgentSystemPromptZHNativeVsXMLTools(t *testing.T) {
	baseCtx := &AgentContext{
		Config: &config.Config{
			Language: "zh",
			Story:    config.StoryConfig{ChapterCount: 10, TargetWordsPerChapter: 2500},
		},
		State: &story.Progress{Title: "测试", Phase: "writing"},
	}

	gemCtx := *baseCtx
	gemCtx.APICfg = &config.APIConfig{BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Model: "gemini-4-hydrogen"}
	gemPrompt := buildAgentSystemPromptZH(&gemCtx, "")
	if strings.Contains(gemPrompt, "<tool_call>") {
		t.Fatalf("expected Gemini prompt to omit XML <tool_call> instructions")
	}
	if !strings.Contains(gemPrompt, "function calling") {
		t.Fatalf("expected Gemini prompt to instruct native function calling")
	}

	dsCtx := *baseCtx
	dsCtx.APICfg = &config.APIConfig{BaseURL: "https://api.deepseek.com", Model: "deepseek-chat"}
	dsPrompt := buildAgentSystemPromptZH(&dsCtx, buildToolDescriptions(getBuiltinTools()))
	if !strings.Contains(dsPrompt, "<tool_call>") {
		t.Fatalf("expected non-Gemini prompt to keep XML <tool_call> instructions")
	}
}
