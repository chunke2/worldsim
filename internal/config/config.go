package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"worldsim/internal/fsutil"
	"worldsim/internal/i18n"
)

type APIConfig struct {
	Providers           map[string]Provider `json:"providers,omitempty"`
	DefaultProvider     string              `json:"default_provider,omitempty"`
	APIKey              string              `json:"api_key"`
	BaseURL             string              `json:"base_url"`
	URLStrict           bool                `json:"url_strict,omitempty"` // true = 不自动插入 /v1，仅补 /chat/completions
	Model               string              `json:"model"`
	Models              []string            `json:"models,omitempty"`     // compatibility service model catalog for UI selection
	MaxTokens           int                 `json:"max_tokens,omitempty"` // 0 = 模型默认；Agent 调用建议 ≥ 8192
	HTTPTimeoutSeconds  int                 `json:"http_timeout_seconds"`
	AgentMaxSteps       int                 `json:"agent_max_steps,omitempty"` // 对话助理单轮最大工具调用步数（0 = 默认 120）
	ContextBudgetTokens int                 `json:"context_budget_tokens"` // 全书优化上下文预算，默认 900000
	ProxyURL            string              `json:"proxy_url,omitempty"`   // 可选：HTTP CONNECT 代理。容器内经宿主直连中转站时填 http://host.docker.internal:<port>；空=直连
	ModelTiers          map[string]string   `json:"model_tiers,omitempty"` // 模型分层：fast/normal/premium → 模型名（缺省用 Model）
	// ExtraBody 原样并入每次 chat/completions 请求体的顶层字段，例如 {"enable_thinking": false}。
	// 用途：推理模型会把 max_tokens 大量消耗在思考通道上，长 JSON 输出（素材规划/大纲/章节等）
	// 常见 finish_reason=length 且正文为空；关掉思考通道可显著提速并避免空正文。
	Temperature      *float64       `json:"temperature,omitempty"`
	FrequencyPenalty *float64       `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64       `json:"presence_penalty,omitempty"`
	ExtraBody        map[string]any `json:"extra_body,omitempty"`
	// Novel overrides affect prose generation only, never character decisions.
	Novel *GenerationConfig `json:"novel,omitempty"`
}

type GenerationConfig struct {
	BaseURL             string         `json:"base_url,omitempty"`
	APIKey              string         `json:"api_key,omitempty"`
	URLStrict           *bool          `json:"url_strict,omitempty"`
	ProxyURL            *string        `json:"proxy_url,omitempty"`
	ContextBudgetTokens int            `json:"context_budget_tokens,omitempty"`
	Model               string         `json:"model,omitempty"`
	MaxTokens           int            `json:"max_tokens,omitempty"`
	HTTPTimeoutSeconds  int            `json:"http_timeout_seconds,omitempty"`
	Temperature         *float64       `json:"temperature,omitempty"`
	FrequencyPenalty    *float64       `json:"frequency_penalty,omitempty"`
	PresencePenalty     *float64       `json:"presence_penalty,omitempty"`
	ExtraBody           map[string]any `json:"extra_body,omitempty"`
}

func SaveAPIConfig(c *APIConfig, path string) error {
	if err := ValidateSavedAgentReferences(path, c); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b)
}

// MergeAPIConfig preserves omitted fields and blank credentials. Clearing a key
// requires clear_api_key=true; provider entries support the same operation.
func MergeAPIConfig(base *APIConfig, patch []byte) (*APIConfig, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(patch, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, fmt.Errorf("API 配置必须是 JSON 对象")
	}
	if raw, ok := fields["revision"]; ok {
		var revision string
		if err := json.Unmarshal(raw, &revision); err != nil || revision != APIRevision(base) {
			return nil, ErrRevisionConflict
		}
	}
	var out APIConfig
	if base != nil {
		b, err := json.Marshal(base)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
	}
	if err := mergePrivatePatch(&out, fields); err != nil {
		return nil, err
	}
	if out.MaxTokens < 0 || out.HTTPTimeoutSeconds < 0 {
		return nil, fmt.Errorf("token 和超时不能为负数")
	}
	seenModels := map[string]bool{}
	for _, model := range out.Models {
		if strings.TrimSpace(model) == "" || model != strings.TrimSpace(model) || seenModels[model] {
			return nil, fmt.Errorf("模型目录包含空白、重复或首尾空格")
		}
		seenModels[model] = true
	}
	if out.Novel != nil && (out.Novel.MaxTokens < 0 || out.Novel.HTTPTimeoutSeconds < 0 || out.Novel.ContextBudgetTokens < 0) {
		return nil, fmt.Errorf("小说生成 token、上下文预算和超时不能为负数")
	}
	if err := out.MigrateProviders(); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *APIConfig) NovelConfig() *APIConfig {
	if c == nil {
		return nil
	}
	out, _ := MergeAPIConfig(c, []byte(`{}`))
	out.Model = c.TierModel("premium")
	if c.Novel != nil {
		if nextBaseURL := strings.TrimSpace(c.Novel.BaseURL); nextBaseURL != "" {
			if nextBaseURL != strings.TrimSpace(c.BaseURL) {
				out.BaseURL = nextBaseURL
				// Never reuse the primary provider's API key or ExtraBody on a different endpoint.
				out.APIKey = c.Novel.APIKey
				out.ExtraBody = nil
			} else {
				out.BaseURL = nextBaseURL
				if c.Novel.APIKey != "" {
					out.APIKey = c.Novel.APIKey
				}
			}
		} else if c.Novel.APIKey != "" {
			out.APIKey = c.Novel.APIKey
		}
		if c.Novel.URLStrict != nil {
			out.URLStrict = *c.Novel.URLStrict
		}
		if c.Novel.ProxyURL != nil {
			out.ProxyURL = *c.Novel.ProxyURL
		}
		if c.Novel.ContextBudgetTokens > 0 {
			out.ContextBudgetTokens = c.Novel.ContextBudgetTokens
		}
		if c.Novel.Model != "" {
			out.Model = c.Novel.Model
		}
		if c.Novel.MaxTokens > 0 {
			out.MaxTokens = c.Novel.MaxTokens
		}
		if c.Novel.HTTPTimeoutSeconds > 0 {
			out.HTTPTimeoutSeconds = c.Novel.HTTPTimeoutSeconds
		}
		if c.Novel.Temperature != nil {
			v := *c.Novel.Temperature
			out.Temperature = &v
		}
		if c.Novel.FrequencyPenalty != nil {
			v := *c.Novel.FrequencyPenalty
			out.FrequencyPenalty = &v
		}
		if c.Novel.PresencePenalty != nil {
			v := *c.Novel.PresencePenalty
			out.PresencePenalty = &v
		}
		if c.Novel.ExtraBody != nil {
			extraCopy := make(map[string]any, len(c.Novel.ExtraBody))
			for k, v := range c.Novel.ExtraBody {
				extraCopy[k] = v
			}
			out.ExtraBody = extraCopy
		}
	}
	if out.MaxTokens == 0 {
		out.MaxTokens = 16384
	}
	return out
}

// TierModel 返回指定档位的模型名；未配置该档位则回退 Model
func (c *APIConfig) TierModel(tier string) string {
	if c != nil && c.ModelTiers != nil {
		if m, ok := c.ModelTiers[tier]; ok && m != "" {
			return m
		}
	}
	if c != nil {
		return c.Model
	}
	return ""
}

// TieredConfig 返回某档位的配置副本（换 Model），供分层调用
func (c *APIConfig) TieredConfig(tier string) *APIConfig {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Model = c.TierModel(tier)
	return &cp
}

type Config struct {
	// ProjectFormatVersion identifies the on-disk project layout. It is
	// written when a v3 project is created so newer binaries never need to
	// guess whether an unmarked project is safe to open.
	ProjectFormatVersion int           `json:"project_format_version"`
	Language             string        `json:"language"` // "zh" 或 "en"，影响 AI 提示词与生成内容；旧项目缺省视为 "zh"
	Story                StoryConfig   `json:"story"`
	Prompts              PromptsConfig `json:"prompts"`
	SkillConfig          *SkillConfig  `json:"skill_config,omitempty"`
}

type StoryConfig struct {
	Type                  string `json:"type"`
	Title                 string `json:"title"`
	ChapterCount          int    `json:"chapter_count"`
	TargetWordsPerChapter int    `json:"target_words_per_chapter"`
	WritingStyle          string `json:"writing_style"`
	WritingPOV            string `json:"writing_pov"` // 叙述视角，如第一人称女主、第三人称限知等
	StorySynopsis         string `json:"story_synopsis"`
}

type PromptsConfig struct {
	OutlineGeneration             string `json:"outline_generation"`
	ChapterWriting                string `json:"chapter_writing"`
	ChapterRevision               string `json:"chapter_revision"`
	ChapterSegmentRevision        string `json:"chapter_segment_revision"`
	ChapterSummary                string `json:"chapter_summary"`
	FactCheck                     string `json:"fact_check"`
	OutlineRevision               string `json:"outline_revision"`
	ForeshadowPlanning            string `json:"foreshadow_planning"`
	ForeshadowUpdate              string `json:"foreshadow_update"`
	ContinuationOutlineGeneration string `json:"continuation_outline_generation"`
	SettingsReconciliation        string `json:"settings_reconciliation"`
	TransitionSmoothing           string `json:"transition_smoothing"`
	OutlineConsistencyCheck       string `json:"outline_consistency_check"`
	ForeshadowOutlineConsistency  string `json:"foreshadow_outline_consistency"`
	OutlineCharacterCheck         string `json:"outline_character_check"`
	WritingConflictAnalysis       string `json:"writing_conflict_analysis"`
	BookDiagnosis                 string `json:"book_diagnosis"`
	BookConsistencyCheck          string `json:"book_consistency_check"`
	BookRoadmap                   string `json:"book_roadmap"`
	MemoryUpdate                  string `json:"memory_update"`
	ArcSkeleton                   string `json:"arc_skeleton"`
	ArcChapterOutline             string `json:"arc_chapter_outline"`
	ArcSummary                    string `json:"arc_summary"`
	ImportMetaAnalysis            string `json:"import_meta_analysis"`
	ImportChapterAnalysis         string `json:"import_chapter_analysis"`
}

// DefaultContextBudgetTokens is the fallback context budget when the model's
// real context window cannot be fetched.
const DefaultContextBudgetTokens = 300000

// ProjectFormatVersion is the only on-disk project layout this binary writes.
const ProjectFormatVersion = 3

func DefaultAPIConfig() *APIConfig {
	return &APIConfig{
		HTTPTimeoutSeconds:  300,
		ContextBudgetTokens: DefaultContextBudgetTokens,
	}
}

func DefaultConfig() *Config {
	return DefaultConfigForLang(i18n.LangZH)
}

func DefaultConfigForLang(lang string) *Config {
	lang = i18n.NormalizeLanguage(lang)
	cfg := &Config{
		ProjectFormatVersion: ProjectFormatVersion,
		Language:             lang,
		Story: StoryConfig{
			ChapterCount:          12,
			TargetWordsPerChapter: 5000,
		},
		SkillConfig: &SkillConfig{
			EnabledSkills: make(map[string]bool),
		},
	}
	cfg.Prompts.ApplyDefaults(lang)
	return cfg
}

func LoadAPIConfig(path string) (*APIConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := DefaultAPIConfig()
			if saveErr := saveAPIConfig(path, cfg); saveErr != nil {
				return nil, fmt.Errorf("创建默认API配置文件失败: %w", saveErr)
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("读取API配置文件失败: %w", err)
	}

	var cfg APIConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("解析API配置文件失败: %w", err)
	}

	if cfg.HTTPTimeoutSeconds <= 0 {
		cfg.HTTPTimeoutSeconds = 300
	}
	if err := cfg.MigrateProviders(); err != nil {
		return nil, err
	}
	// ContextBudgetTokens <= 0 is filled in by llm.EnsureContextBudget at
	// startup (needs an API round-trip, so it lives outside this package).

	return &cfg, nil
}

func saveAPIConfig(path string, cfg *APIConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, data)
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := DefaultConfig()
			if saveErr := SaveConfig(path, cfg); saveErr != nil {
				return nil, fmt.Errorf("创建默认配置文件失败: %w", saveErr)
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	if cfg.Story.ChapterCount <= 0 {
		cfg.Story.ChapterCount = 12
	}
	if cfg.Story.TargetWordsPerChapter <= 0 {
		cfg.Story.TargetWordsPerChapter = 5000
	}

	cfg.Language = i18n.NormalizeLanguage(cfg.Language)

	// 保存 applyDefaults 前的 prompts 状态，用于判断是否有字段被填充
	oldPrompts := cfg.Prompts
	cfg.Prompts.ApplyDefaults(cfg.Language)
	// 如果有字段被填充（从空变为默认值），写回磁盘
	if cfg.Prompts != oldPrompts {
		SaveConfig(path, &cfg)
	}

	if cfg.SkillConfig == nil {
		cfg.SkillConfig = &SkillConfig{
			EnabledSkills: make(map[string]bool),
		}
	} else {
		cfg.SkillConfig.ApplyDefaults()
	}

	return &cfg, nil
}

type SkillConfig struct {
	EnabledSkills map[string]bool `json:"enabled_skills"`
}

func (sc *SkillConfig) ApplyDefaults() {
	if sc.EnabledSkills == nil {
		sc.EnabledSkills = make(map[string]bool)
	}
}

func SaveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, data)
}

// applyDefaults fills empty fields with the language-specific defaults.
// Existing non-empty fields are NEVER overwritten — this is what makes
// old projects (with persisted Chinese prompts) keep working after upgrade.
func (p *PromptsConfig) ApplyDefaults(lang string) {
	defaults := DefaultPromptsForLang(lang)
	if p.OutlineGeneration == "" {
		p.OutlineGeneration = defaults.OutlineGeneration
	}
	if p.ChapterWriting == "" {
		p.ChapterWriting = defaults.ChapterWriting
	}
	if p.ChapterRevision == "" {
		p.ChapterRevision = defaults.ChapterRevision
	}
	if p.ChapterSegmentRevision == "" {
		p.ChapterSegmentRevision = defaults.ChapterSegmentRevision
	}
	if p.ChapterSummary == "" {
		p.ChapterSummary = defaults.ChapterSummary
	}
	if p.FactCheck == "" {
		p.FactCheck = defaults.FactCheck
	}
	if p.OutlineRevision == "" {
		p.OutlineRevision = defaults.OutlineRevision
	}
	if p.ForeshadowPlanning == "" {
		p.ForeshadowPlanning = defaults.ForeshadowPlanning
	}
	if p.ForeshadowUpdate == "" {
		p.ForeshadowUpdate = defaults.ForeshadowUpdate
	}
	if p.ContinuationOutlineGeneration == "" {
		p.ContinuationOutlineGeneration = defaults.ContinuationOutlineGeneration
	}
	if p.SettingsReconciliation == "" {
		p.SettingsReconciliation = defaults.SettingsReconciliation
	}
	if p.TransitionSmoothing == "" {
		p.TransitionSmoothing = defaults.TransitionSmoothing
	}
	if p.OutlineConsistencyCheck == "" {
		p.OutlineConsistencyCheck = defaults.OutlineConsistencyCheck
	}
	if p.ForeshadowOutlineConsistency == "" {
		p.ForeshadowOutlineConsistency = defaults.ForeshadowOutlineConsistency
	}
	if p.OutlineCharacterCheck == "" {
		p.OutlineCharacterCheck = defaults.OutlineCharacterCheck
	}
	if p.WritingConflictAnalysis == "" {
		p.WritingConflictAnalysis = defaults.WritingConflictAnalysis
	}
	if p.BookDiagnosis == "" {
		p.BookDiagnosis = defaults.BookDiagnosis
	}
	if p.BookConsistencyCheck == "" {
		p.BookConsistencyCheck = defaults.BookConsistencyCheck
	}
	if p.BookRoadmap == "" {
		p.BookRoadmap = defaults.BookRoadmap
	}
	if p.MemoryUpdate == "" {
		p.MemoryUpdate = defaults.MemoryUpdate
	}
	if p.ArcSkeleton == "" {
		p.ArcSkeleton = defaults.ArcSkeleton
	}
	if p.ArcChapterOutline == "" {
		p.ArcChapterOutline = defaults.ArcChapterOutline
	}
	if p.ArcSummary == "" {
		p.ArcSummary = defaults.ArcSummary
	}
	if p.ImportMetaAnalysis == "" {
		p.ImportMetaAnalysis = defaults.ImportMetaAnalysis
	}
	if p.ImportChapterAnalysis == "" {
		p.ImportChapterAnalysis = defaults.ImportChapterAnalysis
	}
}

func DefaultPromptsForLang(lang string) PromptsConfig {
	if i18n.NormalizeLanguage(lang) == i18n.LangEN {
		return DefaultPromptsEN
	}
	return DefaultPromptsZH
}
