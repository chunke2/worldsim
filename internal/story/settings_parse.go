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

type parsedSettingsPayload struct {
	StorySynopsis string `json:"story_synopsis,omitempty"`
	CoreRules     []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Tags        string `json:"tags,omitempty"`
	} `json:"core_rules,omitempty"`
	Characters []struct {
		Name        string `json:"name"`
		Age         string `json:"age,omitempty"`
		Appearance  string `json:"appearance,omitempty"`
		Personality string `json:"personality,omitempty"`
		Background  string `json:"background,omitempty"`
		Motivation  string `json:"motivation,omitempty"`
		Abilities   string `json:"abilities,omitempty"`
		Notes       string `json:"notes,omitempty"`
	} `json:"characters,omitempty"`
	Worldview []struct {
		Category    string `json:"category"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Tags        string `json:"tags,omitempty"`
	} `json:"worldview,omitempty"`
	Organizations []struct {
		Name        string `json:"name"`
		Type        string `json:"type,omitempty"`
		Description string `json:"description"`
	} `json:"organizations,omitempty"`
}

type ParseSettingsResult struct {
	AddedRules         int  `json:"added_rules"`
	AddedCharacters    int  `json:"added_characters"`
	AddedWorldview     int  `json:"added_worldview"`
	AddedOrganizations int  `json:"added_organizations"`
	UpdatedSynopsis    bool `json:"updated_synopsis"`
}

// ParseSettingsFileAction uses the configured LLM to read uploaded lore/spec
// files and extract structured settings. scope="rules" extracts only core
// numeric boundaries and hard prohibitions; scope="all" extracts rules,
// characters, worldview entries, organizations, and synopsis (if empty).
func ParseSettingsFileAction(ctx context.Context, apiCfg *config.APIConfig, cfg *config.Config, settings *ProjectSettings, rawText, scope string) (*ParseSettingsResult, error) {
	ctx = llm.WithSpan(ctx, "设定文件解析")
	if err := llm.ValidateConfig(apiCfg); err != nil {
		return nil, err
	}
	rawText = strings.TrimSpace(rawText)
	if rawText == "" {
		return nil, fmt.Errorf("上传的文件内容为空")
	}
	if settings == nil {
		return nil, fmt.Errorf("设定未加载")
	}

	const maxRunes = 60000
	runes := []rune(rawText)
	if len(runes) > maxRunes {
		rawText = string(runes[:maxRunes])
	}

	lang := i18n.LangZH
	if cfg != nil {
		lang = i18n.NormalizeLanguage(cfg.Language)
	}

	var systemPrompt string
	if scope == "rules" {
		systemPrompt = `你是严谨的长篇小说设定审计官。请仔细阅读用户上传的设定/数值/大纲文件，提炼总结出所有「核心数值边界与硬性禁令」（例如：战力/境界跨级限制、能力代价/冷却、资源守恒、不可违背的世界铁律或人物禁忌）。
仅输出纯 JSON 对象（不要 Markdown 代码块），格式：
{"core_rules":[{"name":"规则简短标题","description":"具体可核查的数值或禁令条款","tags":"数值/禁令"}]}`
		if lang == i18n.LangEN {
			systemPrompt = `You are a strict novel continuity auditor. Read the uploaded document(s) and extract all concrete, verifiable 'core numeric boundaries and hard prohibitions'. Output ONLY a JSON object (no markdown fences): {"core_rules":[{"name":"Short title","description":"Specific verifiable rule","tags":"numeric/prohibition"}]}`
		}
	} else {
		systemPrompt = `你是专业的小说设定整理助手。请仔细阅读用户上传的设定文件，将其忠实提炼归类为结构化 JSON：
1. core_rules：核心数值边界、战力限制、能力代价与硬性禁令。
2. characters：主要角色信息。
3. worldview：地理(geography)、势力(faction)、历史(history)、其他(other)设定条目。
4. organizations：组织/宗门/机构。
5. story_synopsis：若文件包含整体故事梗概可提炼一段，否则留空。
仅输出纯 JSON 对象（不要 Markdown 代码块），格式：
{"story_synopsis":"","core_rules":[{"name":"","description":"","tags":""}],"characters":[{"name":"","age":"","appearance":"","personality":"","background":"","motivation":"","abilities":"","notes":""}],"worldview":[{"category":"geography|faction|history|other","name":"","description":"","tags":""}],"organizations":[{"name":"","type":"","description":""}]}`
		if lang == i18n.LangEN {
			systemPrompt = `You are a novel lore organizer. Read the uploaded document(s) and extract structured JSON: core_rules (numeric boundaries & hard prohibitions), characters, worldview (category: geography|faction|history|other), organizations, and story_synopsis (if present). Output ONLY a JSON object without markdown fences.`
		}
	}

	rawResp, err := llm.CallAPI(ctx, apiCfg, systemPrompt, rawText)
	if err != nil {
		return nil, err
	}

	cleaned := cleanJSONResponse(rawResp)
	var parsed parsedSettingsPayload
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("解析 AI 返回的设定 JSON 失败: %w", err)
	}

	res := &ParseSettingsResult{}

	existingRuleNames := map[string]bool{}
	existingWvNames := map[string]bool{}
	for _, w := range settings.Worldview {
		if w.Category == "rule" {
			existingRuleNames[strings.TrimSpace(w.Name)] = true
		} else {
			existingWvNames[strings.TrimSpace(w.Name)] = true
		}
	}

	for _, r := range parsed.CoreRules {
		name := strings.TrimSpace(r.Name)
		desc := strings.TrimSpace(r.Description)
		if name == "" || desc == "" || existingRuleNames[name] {
			continue
		}
		existingRuleNames[name] = true
		settings.Worldview = append(settings.Worldview, WorldviewEntry{
			ID:          settings.NextWorldviewID(),
			Category:    "rule",
			Name:        name,
			Description: desc,
			Tags:        strings.TrimSpace(r.Tags),
		})
		res.AddedRules++
	}

	if scope != "rules" {
		existingChars := map[string]bool{}
		for _, c := range settings.Characters {
			existingChars[strings.TrimSpace(StripNameMarks(c.Name))] = true
		}
		for _, c := range parsed.Characters {
			name := strings.TrimSpace(StripNameMarks(c.Name))
			if name == "" || existingChars[name] {
				continue
			}
			existingChars[name] = true
			settings.Characters = append(settings.Characters, Character{
				ID:          settings.NextCharacterID(),
				Name:        name,
				Age:         strings.TrimSpace(c.Age),
				Appearance:  strings.TrimSpace(c.Appearance),
				Personality: strings.TrimSpace(c.Personality),
				Background:  strings.TrimSpace(c.Background),
				Motivation:  strings.TrimSpace(c.Motivation),
				Abilities:   strings.TrimSpace(c.Abilities),
				Notes:       strings.TrimSpace(c.Notes),
			})
			res.AddedCharacters++
		}

		validCat := map[string]bool{"geography": true, "faction": true, "history": true, "other": true}
		for _, w := range parsed.Worldview {
			name := strings.TrimSpace(w.Name)
			desc := strings.TrimSpace(w.Description)
			if name == "" || desc == "" || existingWvNames[name] {
				continue
			}
			cat := strings.TrimSpace(w.Category)
			if !validCat[cat] {
				cat = "other"
			}
			existingWvNames[name] = true
			settings.Worldview = append(settings.Worldview, WorldviewEntry{
				ID:          settings.NextWorldviewID(),
				Category:    cat,
				Name:        name,
				Description: desc,
				Tags:        strings.TrimSpace(w.Tags),
			})
			res.AddedWorldview++
		}

		existingOrgs := map[string]bool{}
		for _, o := range settings.Organizations {
			existingOrgs[strings.TrimSpace(o.Name)] = true
		}
		for _, o := range parsed.Organizations {
			name := strings.TrimSpace(o.Name)
			if name == "" || existingOrgs[name] {
				continue
			}
			existingOrgs[name] = true
			settings.Organizations = append(settings.Organizations, Organization{
				ID:          settings.NextOrganizationID(),
				Name:        name,
				Type:        strings.TrimSpace(o.Type),
				Description: strings.TrimSpace(o.Description),
			})
			res.AddedOrganizations++
		}

		if cfg != nil && strings.TrimSpace(cfg.Story.StorySynopsis) == "" && strings.TrimSpace(parsed.StorySynopsis) != "" {
			cfg.Story.StorySynopsis = strings.TrimSpace(parsed.StorySynopsis)
			res.UpdatedSynopsis = true
		}
	}

	return res, nil
}
