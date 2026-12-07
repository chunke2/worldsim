package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyProviderMigrationDoesNotRewriteSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.json")
	source := []byte(`{"base_url":"https://old.example/v1","api_key":"KEY-CANARY","model":"old","models":["cheap","strong"],"max_tokens":9000,"extra_body":{"thinking":false}}`)
	if err := os.WriteFile(path, source, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAPIConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(source, after) {
		t.Fatal("load rewrote user config")
	}
	if cfg.DefaultProvider != LegacyProviderID || cfg.Providers[LegacyProviderID].APIKey != "KEY-CANARY" {
		t.Fatal("legacy migration lost provider/key")
	}
	if got := cfg.Providers[LegacyProviderID].Models; len(got) != 2 || got[0] != "cheap" || got[1] != "strong" {
		t.Fatal("legacy migration lost selectable model catalog")
	}
	next, err := MergeAPIConfig(cfg, []byte(`{"model":"new","api_key":""}`))
	if err != nil {
		t.Fatal(err)
	}
	if next.APIKey != "KEY-CANARY" || next.MaxTokens != 9000 || next.ExtraBody["thinking"] != false {
		t.Fatal("partial update lost fields")
	}
	if err := SaveAPIConfig(next, path); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadAPIConfig(path)
	if err != nil || reloaded.Providers[LegacyProviderID].APIKey != next.APIKey {
		t.Fatal("migration round trip failed")
	}
}

func TestCompatibilityModelCatalogRejectsAmbiguousEntries(t *testing.T) {
	base := &APIConfig{BaseURL: "https://api.example", Model: "cheap"}
	for _, patch := range []string{
		`{"models":["cheap","cheap"]}`,
		`{"models":[" cheap"]}`,
		`{"models":[""]}`,
	} {
		if _, err := MergeAPIConfig(base, []byte(patch)); err == nil {
			t.Fatalf("accepted invalid model catalog: %s", patch)
		}
	}
}

func TestProviderPartialPatchPreservesOtherProvidersAndSecrets(t *testing.T) {
	r, _ := runtimeFixture()
	base := &APIConfig{Providers: r.Providers, DefaultProvider: "primary", ExtraBody: map[string]any{"custom": true}, Novel: &GenerationConfig{MaxTokens: 18000, ExtraBody: map[string]any{"writing": true}}}
	p := base.Providers["primary"]
	p.ExtraBody = map[string]any{"advanced": true}
	base.Providers["primary"] = p
	next, err := MergeAPIConfig(base, []byte(`{"providers":{"primary":{"name":"Updated","api_key":""}},"novel":{"model":"writer"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if next.Providers["primary"].APIKey != "PRIVATE-KEY-CANARY" || len(next.Providers) != 2 || next.Providers["primary"].ExtraBody["advanced"] != true || next.Novel.MaxTokens != 18000 || next.Novel.ExtraBody["writing"] != true {
		t.Fatal("nested patch lost advanced fields")
	}
	if base.Providers["primary"].Name != "Primary" || base.Novel.Model != "" {
		t.Fatal("merge mutated base")
	}
	b, _ := json.Marshal(PublicAPIConfig(next))
	if strings.Contains(string(b), "CANARY") || strings.Contains(string(b), "advanced") {
		t.Fatal("public view leaked private fields")
	}
	// Posting the public projection must preserve all omitted private fields.
	roundTrip, err := MergeAPIConfig(next, b)
	if err != nil || roundTrip.Providers["primary"].APIKey != next.Providers["primary"].APIKey || roundTrip.Novel.ExtraBody["writing"] != true {
		t.Fatal("public round trip erased secrets")
	}
}

func TestCredentialRetentionReplacementAndEndpointChange(t *testing.T) {
	base := &APIConfig{BaseURL: "https://old.example/v1", APIKey: "OLD-KEY"}
	for _, patch := range []string{`{}`, `{"api_key":""}`, `{"api_key":null}`} {
		got, err := MergeAPIConfig(base, []byte(patch))
		if err != nil || got.APIKey != "OLD-KEY" {
			t.Fatal("blank key cleared saved credential")
		}
	}
	for _, patch := range []string{`{"base_url":"https://other.example/v1"}`, `{"base_url":"https://other.example/v1","api_key":""}`} {
		if _, err := MergeAPIConfig(base, []byte(patch)); err == nil {
			t.Fatal("retained key could be sent to changed endpoint")
		}
	}
	got, err := MergeAPIConfig(base, []byte(`{"clear_api_key":true}`))
	if err != nil || got.APIKey != "" || got.Providers[LegacyProviderID].APIKey != "" {
		t.Fatal("explicit key clearing failed")
	}
	got, err = MergeAPIConfig(base, []byte(`{"base_url":"https://other.example/v1","api_key":"NEW-KEY"}`))
	if err != nil || got.APIKey != "NEW-KEY" {
		t.Fatal("explicit replacement failed")
	}
	r, _ := runtimeFixture()
	base = &APIConfig{Providers: r.Providers}
	if _, err := MergeAPIConfig(base, []byte(`{"providers":{"primary":{"base_url":"https://other.example/v1","api_key":""}}}`)); err == nil {
		t.Fatal("provider endpoint change reused stored key")
	}
}

func TestNovelIndependentEndpointAndSecretPreservation(t *testing.T) {
	urlStrict := true
	proxy := ""
	temp := 0.9
	base := &APIConfig{
		BaseURL:             "https://generativelanguage.googleapis.com/v1beta/openai",
		APIKey:              "PRIMARY-GEMINI-KEY",
		Model:               "gemini-4-hydrogen",
		ProxyURL:            "http://127.0.0.1:7890",
		ContextBudgetTokens: 900000,
		ExtraBody:           map[string]any{"reasoning_effort": "low"},
		Novel: &GenerationConfig{
			BaseURL:             "http://127.0.0.1:18000/v1",
			APIKey:              "NOVEL-LOCAL-KEY",
			URLStrict:           &urlStrict,
			ProxyURL:            &proxy,
			ContextBudgetTokens: 22000,
			Model:               "eva-qwen2.5-32b",
			MaxTokens:           8192,
			Temperature:         &temp,
			ExtraBody:           map[string]any{"min_p": 0.05},
		},
	}

	novelCfg := base.NovelConfig()
	if novelCfg.BaseURL != "http://127.0.0.1:18000/v1" || novelCfg.APIKey != "NOVEL-LOCAL-KEY" {
		t.Fatalf("unexpected novel endpoint/key: %#v", novelCfg)
	}
	if !novelCfg.URLStrict || novelCfg.ProxyURL != "" || novelCfg.ContextBudgetTokens != 22000 {
		t.Fatalf("novel runtime overrides not applied: %#v", novelCfg)
	}
	if novelCfg.ExtraBody["min_p"] != 0.05 || novelCfg.ExtraBody["reasoning_effort"] != nil {
		t.Fatalf("unexpected novel extra_body: %#v", novelCfg.ExtraBody)
	}
	if base.BaseURL != "https://generativelanguage.googleapis.com/v1beta/openai" || base.APIKey != "PRIMARY-GEMINI-KEY" || base.ContextBudgetTokens != 900000 {
		t.Fatal("NovelConfig mutated parent config")
	}

	// Different Novel.BaseURL without Novel.APIKey must never inherit primary APIKey or ExtraBody.
	noKeyBase := &APIConfig{
		BaseURL:   "https://primary.example/v1",
		APIKey:    "PRIMARY-SECRET",
		ExtraBody: map[string]any{"primary_only": true},
		Novel:     &GenerationConfig{BaseURL: "http://127.0.0.1:18000/v1", Model: "eva"},
	}
	noKeyNovel := noKeyBase.NovelConfig()
	if noKeyNovel.APIKey != "" || noKeyNovel.ExtraBody != nil {
		t.Fatalf("leaked primary credentials or extra_body to novel endpoint: key=%q extra=%#v", noKeyNovel.APIKey, noKeyNovel.ExtraBody)
	}

	// PublicAPIConfig must redact Novel.APIKey & ExtraBody, and round-trip preserves them.
	pubBytes, err := json.Marshal(PublicAPIConfig(base))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pubBytes), "NOVEL-LOCAL-KEY") || strings.Contains(string(pubBytes), "min_p") {
		t.Fatalf("PublicAPIConfig leaked private novel fields: %s", string(pubBytes))
	}
	roundTrip, err := MergeAPIConfig(base, pubBytes)
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.Novel == nil || roundTrip.Novel.APIKey != "NOVEL-LOCAL-KEY" || roundTrip.Novel.ExtraBody["min_p"] != 0.05 || *roundTrip.Novel.Temperature != 0.9 {
		t.Fatalf("PublicAPIConfig round-trip lost novel secrets/options: %#v", roundTrip.Novel)
	}

	// Changing novel.base_url with existing key and no new key/clear flag must fail.
	if _, err := MergeAPIConfig(base, []byte(`{"novel":{"base_url":"http://other.local:18000/v1"}}`)); err == nil {
		t.Fatal("novel endpoint change reused stored novel key")
	}

	// PublicAPIConfig exposes novel.temperature safely, and {"novel":null} clears split mode without touching primary config.
	var pubMap map[string]any
	if err := json.Unmarshal(pubBytes, &pubMap); err != nil {
		t.Fatal(err)
	}
	novelView, ok := pubMap["novel"].(map[string]any)
	if !ok || novelView["temperature"] != 0.9 {
		t.Fatalf("expected novel.temperature=0.9 in PublicAPIConfig, got %#v", pubMap["novel"])
	}
	cleared, err := MergeAPIConfig(base, []byte(`{"novel":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Novel != nil {
		t.Fatalf("expected Novel=nil after null patch, got %#v", cleared.Novel)
	}
	if cleared.BaseURL != "https://generativelanguage.googleapis.com/v1beta/openai" || cleared.APIKey != "PRIMARY-GEMINI-KEY" || cleared.Model != "gemini-4-hydrogen" {
		t.Fatalf("clearing Novel modified primary config: %#v", cleared)
	}
}
