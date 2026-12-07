package story

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"worldsim/internal/config"
	"worldsim/internal/fsutil"
	"worldsim/internal/i18n"
	"worldsim/internal/llm"
)

type GlossaryEntry struct {
	ID         string `json:"id"`
	Term       string `json:"term"`
	Alias      string `json:"alias,omitempty"`
	Category   string `json:"category,omitempty"`
	Definition string `json:"definition"`
}

type PowerRank struct {
	ID       string `json:"id"`
	Order    int    `json:"order"`
	Name     string `json:"name"`
	Criteria string `json:"criteria,omitempty"`
	Limits   string `json:"limits,omitempty"`
	Cost     string `json:"cost,omitempty"`
}

type AbilityEntry struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // ability | profession | artifact
	Name   string `json:"name"`
	Tier   string `json:"tier,omitempty"`
	Owner  string `json:"owner,omitempty"`
	Effect string `json:"effect"`
	Cost   string `json:"cost,omitempty"`
}

type Codex struct {
	Glossary   []GlossaryEntry `json:"glossary"`
	PowerRanks []PowerRank     `json:"power_ranks"`
	Abilities  []AbilityEntry  `json:"abilities"`
}

func CodexPath(projectDir string) string {
	return filepath.Join(projectDir, "codex.json")
}

func LoadCodex(projectDir string) (*Codex, error) {
	if projectDir == "" {
		return &Codex{}, nil
	}
	b, err := os.ReadFile(CodexPath(projectDir))
	if err != nil {
		if os.IsNotExist(err) {
			return &Codex{}, nil
		}
		return nil, err
	}
	var c Codex
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func SaveCodex(projectDir string, c *Codex) error {
	if c == nil {
		return nil
	}
	sort.SliceStable(c.PowerRanks, func(i, j int) bool {
		return c.PowerRanks[i].Order < c.PowerRanks[j].Order
	})
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(CodexPath(projectDir), b)
}

func (c *Codex) NextID(prefix string) string {
	return c.nextID(prefix)
}

func (c *Codex) nextID(prefix string) string {
	var ids []string
	for _, g := range c.Glossary {
		ids = append(ids, g.ID)
	}
	for _, p := range c.PowerRanks {
		ids = append(ids, p.ID)
	}
	for _, a := range c.Abilities {
		ids = append(ids, a.ID)
	}
	return nextID(prefix, ids)
}

func matchesAliasList(lowerMatch, alias string) bool {
	if alias == "" || lowerMatch == "" {
		return false
	}
	lowerAlias := strings.ToLower(alias)
	if strings.Contains(lowerMatch, lowerAlias) {
		return true
	}
	parts := strings.FieldsFunc(lowerAlias, func(r rune) bool {
		switch r {
		case '/', '、', ',', '，', ';', '；', '(', ')', '（', '）', '|':
			return true
		default:
			return false
		}
	})
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && strings.Contains(lowerMatch, p) {
			return true
		}
	}
	return false
}

func formatAbilityLine(a AbilityEntry) string {
	line := fmt.Sprintf("- [%s] %s", a.Kind, a.Name)
	if a.Tier != "" {
		line += " (" + a.Tier + ")"
	}
	if a.Owner != "" {
		line += " | 持有/适用: " + a.Owner
	}
	if a.Effect != "" {
		line += " | 效果: " + a.Effect
	}
	if a.Cost != "" {
		line += " | 代价/限制: " + a.Cost
	}
	return line + "\n"
}

func formatGlossaryLine(g GlossaryEntry) string {
	line := fmt.Sprintf("- %s", g.Term)
	if g.Alias != "" {
		line += fmt.Sprintf(" (别名/原名: %s)", g.Alias)
	}
	return line + ": " + g.Definition + "\n"
}

// BuildCodexContext assembles power ranks (always) plus matched abilities and
// matched glossary entries first, then fills remaining budget fairly with
// unmatched abilities and glossary entries up to maxBytes.
func BuildCodexContext(projectDir, matchText string, maxBytes int) string {
	if projectDir == "" || maxBytes <= 0 {
		return ""
	}
	c, err := LoadCodex(projectDir)
	if err != nil || c == nil {
		return ""
	}
	if len(c.PowerRanks) == 0 && len(c.Glossary) == 0 && len(c.Abilities) == 0 {
		return ""
	}

	var b strings.Builder
	lowerMatch := strings.ToLower(matchText)

	if len(c.PowerRanks) > 0 {
		b.WriteString("【战力刻度与境界红线】\n")
		for _, r := range c.PowerRanks {
			line := fmt.Sprintf("- 第%d阶 %s", r.Order, r.Name)
			if r.Limits != "" {
				line += " | 红线/上限: " + r.Limits
			}
			if r.Cost != "" {
				line += " | 代价: " + r.Cost
			}
			if r.Criteria != "" {
				line += " | 特征: " + r.Criteria
			}
			line += "\n"
			if b.Len()+len(line) > maxBytes {
				break
			}
			b.WriteString(line)
		}
		b.WriteString("\n")
	}

	var matchedAbilities, restAbilities []AbilityEntry
	for _, a := range c.Abilities {
		if lowerMatch != "" && (strings.Contains(lowerMatch, strings.ToLower(a.Name)) || (a.Owner != "" && matchesAliasList(lowerMatch, a.Owner))) {
			matchedAbilities = append(matchedAbilities, a)
		} else {
			restAbilities = append(restAbilities, a)
		}
	}

	var matchedGlossary, restGlossary []GlossaryEntry
	for _, g := range c.Glossary {
		if lowerMatch != "" && (strings.Contains(lowerMatch, strings.ToLower(g.Term)) || matchesAliasList(lowerMatch, g.Alias)) {
			matchedGlossary = append(matchedGlossary, g)
		} else {
			restGlossary = append(restGlossary, g)
		}
	}

	var abLines, glLines []string
	appendBounded := func(dst *[]string, line string, limit int) bool {
		if b.Len()+len(line) > limit {
			return false
		}
		*dst = append(*dst, line)
		return true
	}

	// Reserve header overhead estimation when tracking remaining bytes via a counter.
	usedBytes := b.Len()
	abHeader := "【能力 / 职业 / 器物档案】\n"
	glHeader := "【标准术语表（禁止混用别名或写错定义）】\n"

	tryAddLine := func(dst *[]string, header string, line string, budgetLimit int) bool {
		extra := len(line)
		if len(*dst) == 0 {
			extra += len(header) + 1
		}
		if usedBytes+extra > budgetLimit {
			return false
		}
		usedBytes += extra
		*dst = append(*dst, line)
		return true
	}

	// 1. Always emit matched abilities & matched glossary before unmatched filler.
	for _, a := range matchedAbilities {
		if !tryAddLine(&abLines, abHeader, formatAbilityLine(a), maxBytes) {
			break
		}
	}
	for _, g := range matchedGlossary {
		if !tryAddLine(&glLines, glHeader, formatGlossaryLine(g), maxBytes) {
			break
		}
	}

	// 2. Fairly allocate remaining budget to unmatched abilities & glossary.
	rem := maxBytes - usedBytes
	if rem > 0 {
		abLimit := maxBytes
		if len(restAbilities) > 0 && len(restGlossary) > 0 {
			abLimit = usedBytes + rem/2
		}
		for _, a := range restAbilities {
			if !tryAddLine(&abLines, abHeader, formatAbilityLine(a), abLimit) {
				break
			}
		}
		for _, g := range restGlossary {
			if !tryAddLine(&glLines, glHeader, formatGlossaryLine(g), maxBytes) {
				break
			}
		}
		// If glossary didn't use all remaining space, let abilities take any leftover.
		for _, a := range restAbilities {
			line := formatAbilityLine(a)
			alreadyAdded := false
			for _, existing := range abLines {
				if existing == line {
					alreadyAdded = true
					break
				}
			}
			if alreadyAdded {
				continue
			}
			if !tryAddLine(&abLines, abHeader, line, maxBytes) {
				break
			}
		}
	}
	_ = appendBounded

	if len(abLines) > 0 {
		b.WriteString(abHeader)
		for _, l := range abLines {
			b.WriteString(l)
		}
		b.WriteString("\n")
	}
	if len(glLines) > 0 {
		b.WriteString(glHeader)
		for _, l := range glLines {
			b.WriteString(l)
		}
	}

	return strings.TrimSpace(b.String())
}

type ParseCodexResult struct {
	AddedGlossary   int `json:"added_glossary"`
	AddedPowerRanks int `json:"added_power_ranks"`
	AddedAbilities  int `json:"added_abilities"`
}

func ParseCodexFileAction(ctx context.Context, apiCfg *config.APIConfig, cfg *config.Config, projectDir, rawText, scope string) (*Codex, *ParseCodexResult, error) {
	ctx = llm.WithSpan(ctx, "术语战力解析")
	if err := llm.ValidateConfig(apiCfg); err != nil {
		return nil, nil, err
	}
	rawText = strings.TrimSpace(rawText)
	if rawText == "" {
		return nil, nil, fmt.Errorf("文件内容为空")
	}
	c, err := LoadCodex(projectDir)
	if err != nil {
		return nil, nil, err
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

	systemPrompt := `你是严谨的小说设定百科解析器。请仔细阅读用户上传的文件，将内容忠实拆解归类为以下三类结构化 JSON（只提取文件里实际存在的内容，无则留空数组）：
1. "glossary"：标准术语表（term 标准名、alias 别名或英文原名、category 分类、definition 权威定义）
2. "power_ranks"：战力刻度/境界体系（order 数字阶位如1/2/3、name 阶位名、criteria 特征/晋升条件、limits 战力上限与越级红线、cost 代价/反噬）
3. "abilities"：能力/职业行当/神器器物（kind 只能是 "ability" | "profession" | "artifact"、name 名称、tier 对应阶位、owner 持有者或适用者、effect 核心效果、cost 消耗/冷却/限制）
仅输出纯 JSON 对象（不要 Markdown 代码块）：
{"glossary":[{"term":"","alias":"","category":"","definition":""}],"power_ranks":[{"order":1,"name":"","criteria":"","limits":"","cost":""}],"abilities":[{"kind":"ability","name":"","tier":"","owner":"","effect":"","cost":""}]}`

	if lang == i18n.LangEN {
		systemPrompt = `Extract structured novel codex JSON from the uploaded file: "glossary" (term, alias, category, definition), "power_ranks" (order, name, criteria, limits, cost), and "abilities" (kind: ability|profession|artifact, name, tier, owner, effect, cost). Output ONLY JSON without markdown fences.`
	}

	if scope == "glossary" {
		systemPrompt += "\n本次重点提取 glossary。"
	} else if scope == "power" {
		systemPrompt += "\n本次重点提取 power_ranks。"
	} else if scope == "ability" {
		systemPrompt += "\n本次重点提取 abilities。"
	}

	rawResp, err := llm.CallAPI(ctx, apiCfg, systemPrompt, rawText)
	if err != nil {
		return nil, nil, err
	}

	cleaned := cleanJSONResponse(rawResp)
	var parsed struct {
		Glossary   []GlossaryEntry `json:"glossary"`
		PowerRanks []PowerRank     `json:"power_ranks"`
		Abilities  []AbilityEntry  `json:"abilities"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, nil, fmt.Errorf("解析 AI 返回的百科 JSON 失败: %w", err)
	}

	res := &ParseCodexResult{}

	seenGlossary := map[string]bool{}
	for _, g := range c.Glossary {
		seenGlossary[strings.TrimSpace(g.Term)] = true
	}
	for _, g := range parsed.Glossary {
		term := strings.TrimSpace(g.Term)
		def := strings.TrimSpace(g.Definition)
		if term == "" || def == "" || seenGlossary[term] {
			continue
		}
		seenGlossary[term] = true
		c.Glossary = append(c.Glossary, GlossaryEntry{
			ID:         c.nextID("g"),
			Term:       term,
			Alias:      strings.TrimSpace(g.Alias),
			Category:   strings.TrimSpace(g.Category),
			Definition: def,
		})
		res.AddedGlossary++
	}

	seenPower := map[string]bool{}
	for _, p := range c.PowerRanks {
		seenPower[strings.TrimSpace(p.Name)] = true
	}
	for idx, p := range parsed.PowerRanks {
		name := strings.TrimSpace(p.Name)
		if name == "" || seenPower[name] {
			continue
		}
		seenPower[name] = true
		ord := p.Order
		if ord <= 0 {
			ord = len(c.PowerRanks) + idx + 1
		}
		c.PowerRanks = append(c.PowerRanks, PowerRank{
			ID:       c.nextID("p"),
			Order:    ord,
			Name:     name,
			Criteria: strings.TrimSpace(p.Criteria),
			Limits:   strings.TrimSpace(p.Limits),
			Cost:     strings.TrimSpace(p.Cost),
		})
		res.AddedPowerRanks++
	}

	seenAbility := map[string]bool{}
	for _, a := range c.Abilities {
		seenAbility[strings.TrimSpace(a.Name)] = true
	}
	validKind := map[string]bool{"ability": true, "profession": true, "artifact": true}
	for _, a := range parsed.Abilities {
		name := strings.TrimSpace(a.Name)
		if name == "" || seenAbility[name] {
			continue
		}
		seenAbility[name] = true
		k := strings.TrimSpace(a.Kind)
		if !validKind[k] {
			k = "ability"
		}
		c.Abilities = append(c.Abilities, AbilityEntry{
			ID:     c.nextID("a"),
			Kind:   k,
			Name:   name,
			Tier:   strings.TrimSpace(a.Tier),
			Owner:  strings.TrimSpace(a.Owner),
			Effect: strings.TrimSpace(a.Effect),
			Cost:   strings.TrimSpace(a.Cost),
		})
		res.AddedAbilities++
	}

	if err := SaveCodex(projectDir, c); err != nil {
		return nil, nil, err
	}
	return c, res, nil
}
