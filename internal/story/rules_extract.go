package story

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"worldsim/internal/config"
	"worldsim/internal/i18n"
	"worldsim/internal/llm"
)

type extractedRule struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Tags        string `json:"tags,omitempty"`
}

// ExtractCoreRulesAction uses the configured LLM to summarize core numeric
// boundaries, power-scaling constraints, and hard prohibitions from the
// project's synopsis, settings, and outline, returning newly added rules.
func ExtractCoreRulesAction(ctx context.Context, apiCfg *config.APIConfig, cfg *config.Config, settings *ProjectSettings, state *Progress) ([]WorldviewEntry, error) {
	ctx = llm.WithSpan(ctx, "核心规则提炼")
	if err := llm.ValidateConfig(apiCfg); err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, fmt.Errorf("settings not loaded")
	}

	var contextParts []string
	if cfg != nil && strings.TrimSpace(cfg.Story.StorySynopsis) != "" {
		contextParts = append(contextParts, "【故事梗概】\n"+strings.TrimSpace(cfg.Story.StorySynopsis))
	}
	if len(settings.Characters) > 0 {
		var lines []string
		for _, c := range settings.Characters {
			line := fmt.Sprintf("- %s", c.Name)
			if c.Abilities != "" {
				line += " | 能力: " + c.Abilities
			}
			if c.Notes != "" {
				line += " | 备注: " + c.Notes
			}
			lines = append(lines, line)
		}
		contextParts = append(contextParts, "【角色与能力】\n"+strings.Join(lines, "\n"))
	}
	var existingRuleNames = map[string]bool{}
	var existingRules []string
	var otherWorldview []string
	for _, w := range settings.Worldview {
		if w.Category == "rule" {
			existingRuleNames[strings.TrimSpace(w.Name)] = true
			existingRules = append(existingRules, fmt.Sprintf("- %s: %s", w.Name, w.Description))
		} else {
			otherWorldview = append(otherWorldview, fmt.Sprintf("- [%s] %s: %s", w.Category, w.Name, w.Description))
		}
	}
	if len(otherWorldview) > 0 {
		contextParts = append(contextParts, "【已有世界观设定】\n"+strings.Join(otherWorldview, "\n"))
	}
	if len(existingRules) > 0 {
		contextParts = append(contextParts, "【已存在的规则（请勿重复输出）】\n"+strings.Join(existingRules, "\n"))
	}
	if state != nil && len(state.Chapters) > 0 {
		var outLines []string
		limit := len(state.Chapters)
		if limit > 15 {
			limit = 15
		}
		for i := 0; i < limit; i++ {
			ch := state.Chapters[i]
			if strings.TrimSpace(ch.Outline) != "" {
				outLines = append(outLines, fmt.Sprintf("- 第%d章 %s: %s", ch.Num, ch.Title, ch.Outline))
			}
		}
		if len(outLines) > 0 {
			contextParts = append(contextParts, "【前序章节大纲】\n"+strings.Join(outLines, "\n"))
		}
	}

	if len(contextParts) == 0 {
		return nil, fmt.Errorf("请先填写故事梗概、世界观或大纲后再提炼规则")
	}

	lang := i18n.LangZH
	if cfg != nil {
		lang = i18n.NormalizeLanguage(cfg.Language)
	}

	systemPrompt := "你是严谨的长篇小说设定审计官。请从给定材料中提炼出「核心数值边界与硬性禁令」，每条必须具体、可核查（例如：战力/境界跨级限制、能力代价/冷却、资源守恒、不可违背的世界铁律或人物禁忌）。仅输出纯 JSON 数组，不要 Markdown 代码块，格式：[{\"name\":\"规则简短标题\",\"description\":\"具体可核查的数值或禁令条款\",\"tags\":\"数值/禁令\"}]"
	if lang == i18n.LangEN {
		systemPrompt = "You are a strict long-form novel continuity auditor. Extract concrete, verifiable 'core numeric boundaries and hard prohibitions' (power scaling caps, ability costs/cooldowns, resource rules, unbreakable world laws/taboos) from the provided material. Output ONLY a JSON array (no markdown fences): [{\"name\":\"Short rule title\",\"description\":\"Specific verifiable rule or prohibition\",\"tags\":\"numeric/prohibition\"}]"
	}

	userPrompt := strings.Join(contextParts, "\n\n")
	raw, err := llm.CallAPI(ctx, apiCfg, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}

	cleaned := strings.TrimSpace(raw)
	if start := strings.Index(cleaned, "["); start >= 0 {
		if end := strings.LastIndex(cleaned, "]"); end > start {
			cleaned = cleaned[start : end+1]
		}
	}

	var parsed []extractedRule
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("解析 AI 提炼的规则 JSON 失败: %w", err)
	}

	var added []WorldviewEntry
	for _, item := range parsed {
		name := strings.TrimSpace(item.Name)
		desc := strings.TrimSpace(item.Description)
		if name == "" || desc == "" || existingRuleNames[name] {
			continue
		}
		existingRuleNames[name] = true
		entry := WorldviewEntry{
			ID:          settings.NextWorldviewID(),
			Category:    "rule",
			Name:        name,
			Description: desc,
			Tags:        strings.TrimSpace(item.Tags),
		}
		settings.Worldview = append(settings.Worldview, entry)
		added = append(added, entry)
	}
	return added, nil
}
