package story

import (
	"strings"
	"testing"
	"unicode/utf8"

	"worldsim/internal/config"
)

func TestTruncateUTF8BytesAndPinnedDocs(t *testing.T) {
	dir := t.TempDir()
	text := strings.Repeat("黑雾隧道规则", 60)
	if _, err := SaveDoc(dir, "pin.md", []byte(text)); err != nil {
		t.Fatalf("SaveDoc failed: %v", err)
	}
	p := true
	if err := UpdateDoc(dir, "pin.md", nil, &p); err != nil {
		t.Fatalf("UpdateDoc pin failed: %v", err)
	}

	got := BuildPinnedDocsContext(dir, 350)
	if !utf8.ValidString(got) {
		t.Fatalf("BuildPinnedDocsContext returned invalid UTF-8")
	}
	if len(got) > 350 || len(got) < 200 {
		t.Fatalf("unexpected byte length %d", len(got))
	}
}

func TestBuildCodexContextPrioritizesMatchedGlossary(t *testing.T) {
	dir := t.TempDir()
	var abilities []AbilityEntry
	for i := 0; i < 30; i++ {
		abilities = append(abilities, AbilityEntry{
			ID:     nextID("a", nil),
			Kind:   "ability",
			Name:   "无关能力" + string(rune('A'+i)),
			Owner:  "路人甲",
			Effect: strings.Repeat("填充效果说明", 15),
		})
	}
	codex := &Codex{
		PowerRanks: []PowerRank{
			{ID: "p_1", Order: 1, Name: "一阶灰级行者", Limits: "常规武器可伤"},
		},
		Abilities: abilities,
		Glossary: []GlossaryEntry{
			{ID: "g_1", Term: "雾灵", Alias: "壳 / 原住民", Definition: "仅由滞留者刻录"},
		},
	}
	if err := SaveCodex(dir, codex); err != nil {
		t.Fatalf("SaveCodex failed: %v", err)
	}

	ctx := BuildCodexContext(dir, "许安借壳附身", 1200)
	if !strings.Contains(ctx, "雾灵") {
		t.Fatalf("expected matched glossary entry '雾灵' to survive budget cap, got:\n%s", ctx)
	}
}

func TestBuildWorldviewAndCharacterContextImprovements(t *testing.T) {
	settings := &ProjectSettings{
		Characters: []Character{
			{ID: "c_1", Name: "许安", Personality: "冷静"},
			{ID: "c_2", Name: "季沉", Personality: "沉稳"},
		},
		Worldview: []WorldviewEntry{
			{ID: "w_1", Category: "rule", Name: "同域排斥律", Description: "重返旧域指数级反噬"},
			{ID: "w_2", Category: "geography", Name: "青石老隧道", Tags: "昏黄雾,42进3出", Description: "二阶黄域"},
			{ID: "w_3", Category: "geography", Name: "红砖招待所", Tags: "灰域", Description: "一阶野生灰域"},
		},
		Organizations: []Organization{
			{ID: "o_1", Name: "五人暗桩团", Type: "主角团", Description: "散在人海", Members: []string{"c_1", "c_2"}},
		},
		Relations: []Relation{
			{ID: "r_1", SourceID: "c_1", SourceType: "character", TargetID: "c_2", TargetType: "character", Label: "水泵室过命互保"},
		},
	}

	wv := buildWorldviewContextForLang(settings, "许安进入昏黄雾区域并联系五人暗桩团", "zh")
	if !strings.Contains(wv, "同域排斥律") {
		t.Fatalf("expected category=='rule' entry to always be included even when geography tag matched")
	}
	if !strings.Contains(wv, "青石老隧道") {
		t.Fatalf("expected tag-matched geography entry '青石老隧道'")
	}
	if strings.Contains(wv, "红砖招待所") {
		t.Fatalf("did not expect unmatched non-rule entry '红砖招待所'")
	}
	if !strings.Contains(wv, "成员: 许安, 季沉") {
		t.Fatalf("expected resolved member names in org output, got:\n%s", wv)
	}

	chCtx := buildCharacterContextForLang(settings, "许安独自行动", "zh")
	if !strings.Contains(chCtx, "许安 → 季沉: 水泵室过命互保") {
		t.Fatalf("expected resolved relation in character context, got:\n%s", chCtx)
	}
}

func TestExtractSnippetSingleNewlineAndFutureForeshadowFilter(t *testing.T) {
	state := &Progress{
		Chapters: []ChapterState{
			{Num: 1, Content: "第一段内容\n第二段关键细节\n第三段结尾"},
		},
		Foreshadows: []Foreshadow{
			{ID: 1, Name: "当前伏笔", Description: "第一章埋设", PlantChapter: 1, TargetChapter: 10, Status: ForeshadowPlanted},
			{ID: 2, Name: "未来伏笔", Description: "第二十八章才埋设", PlantChapter: 28, TargetChapter: 110, Status: ForeshadowPlanted},
		},
	}

	snip := extractSnippet(state, 1, 2, 50)
	if snip != "第二段关键细节" {
		t.Fatalf("extractSnippet single-newline got %q, want %q", snip, "第二段关键细节")
	}

	fsText := formatActiveForeshadowsForChapterLang(state.Foreshadows, 1, "zh")
	if !strings.Contains(fsText, "当前伏笔") {
		t.Fatalf("expected chapter 1 foreshadow to be included")
	}
	if strings.Contains(fsText, "未来伏笔") {
		t.Fatalf("did not expect future plant_chapter=28 foreshadow in chapter 1")
	}
}

func TestBuiltinRealisticPOVGroundingSkillAndPrompts(t *testing.T) {
	skills := LoadBuiltinSkills()
	var found *Skill
	for i := range skills {
		if skills[i].ID == "realistic-pov-grounding" {
			found = &skills[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected builtin skill realistic-pov-grounding to be loaded")
	}
	if found.Category != "writing" || found.Lang != "zh" || found.Source != "builtin" {
		t.Fatalf("unexpected builtin skill metadata: %+v", *found)
	}
	if !strings.Contains(found.Content, "视角信息隔离") || !strings.Contains(found.Content, "允许模糊估测") {
		t.Fatalf("expected POV and distance calibration sections in realistic-pov-grounding skill")
	}
	if strings.Contains(found.Content, "\x7e") {
		t.Fatalf("builtin skill realistic-pov-grounding must not contain ASCII tilde")
	}
	if !strings.Contains(config.DefaultPromptsZH.ChapterWriting, "有限视角信息隔离") || !strings.Contains(config.DefaultPromptsZH.ChapterWriting, "工程图纸式精确读数") {
		t.Fatalf("expected realistic POV and distance rules in DefaultPromptsZH.ChapterWriting")
	}
	if strings.Contains(config.DefaultPromptsZH.ChapterWriting, "\x7e") {
		t.Fatalf("DefaultPromptsZH.ChapterWriting must not contain ASCII tilde")
	}
	if !strings.Contains(config.DefaultPromptsZH.FactCheck, "视角越界与信息穿帮") || !strings.Contains(config.DefaultPromptsZH.FactCheck, "隧道铭牌/常识公开长度") {
		t.Fatalf("expected realistic POV/distance calibration rule in DefaultPromptsZH.FactCheck")
	}
	if strings.Contains(config.DefaultPromptsZH.FactCheck, "\x7e") {
		t.Fatalf("DefaultPromptsZH.FactCheck must not contain ASCII tilde")
	}
}

func TestFormatFactCheckMinimalRevisionFeedback(t *testing.T) {
	zh := formatFactCheckMinimalRevisionFeedback("1. 未互通姓名直呼季沉\n2. 六百二十米精确距离越界", "zh")
	if !strings.Contains(zh, "最小化局部修订") || !strings.Contains(zh, "六百二十米精确距离越界") {
		t.Fatalf("unexpected ZH minimal revision feedback: %s", zh)
	}
	en := formatFactCheckMinimalRevisionFeedback("1. POV leak", "en")
	if !strings.Contains(en, "minimal, targeted revision") || !strings.Contains(en, "1. POV leak") {
		t.Fatalf("unexpected EN minimal revision feedback: %s", en)
	}
}

func TestFormatAgentSkillsSummaryCompactBuiltinAndPreservesProject(t *testing.T) {
	skills := []Skill{
		{
			ID:          "builtin-huge",
			Name:        "长篇技法手册",
			Description: "仅需摘要",
			Source:      "builtin",
			Lang:        "zh",
			Content:     strings.Repeat("内置技能冗长正文不应在对话调度中展开。", 200),
		},
		{
			ID:          "project-rules",
			Name:        "项目铁律",
			Description: "项目内建宪章",
			Source:      "project",
			Lang:        "zh",
			Content:     "项目专属核心规则正文应当保留。",
		},
	}

	got := FormatAgentSkillsSummary(skills)
	if !strings.Contains(got, "长篇技法手册 (builtin-huge): 仅需摘要") {
		t.Fatalf("expected builtin index entry in agent summary, got:\n%s", got)
	}
	if strings.Contains(got, "内置技能冗长正文不应在对话调度中展开") {
		t.Fatalf("did not expect full builtin skill body inside FormatAgentSkillsSummary")
	}
	if !strings.Contains(got, "项目专属核心规则正文应当保留") {
		t.Fatalf("expected project skill body inside FormatAgentSkillsSummary, got:\n%s", got)
	}
}

func TestBuiltinConciseProseNaturalDialogueSkill(t *testing.T) {
	skills := LoadBuiltinSkills()
	var found *Skill
	for i := range skills {
		if skills[i].ID == "concise-prose-natural-dialogue" {
			found = &skills[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected builtin skill concise-prose-natural-dialogue to be loaded")
	}
	if found.Category != "writing" || found.Lang != "zh" || found.Source != "builtin" {
		t.Fatalf("unexpected builtin skill metadata: %+v", *found)
	}
	for _, needle := range []string{"功能准入", "短轮次", "重复率是多少来着"} {
		if !strings.Contains(found.Content, needle) {
			t.Fatalf("expected %q in concise-prose-natural-dialogue skill", needle)
		}
	}
	if strings.Contains(found.Content, "\x7e") {
		t.Fatalf("builtin skill concise-prose-natural-dialogue must not contain ASCII tilde")
	}
}

func TestBuildStyleAnchorContextSeparatesFromPinnedDocs(t *testing.T) {
	dir := t.TempDir()
	if _, err := SaveDoc(dir, "00_STYLE_ANCHOR.md", []byte("风格样本：门半掩着，只留动作与短对话。")); err != nil {
		t.Fatalf("SaveDoc anchor failed: %v", err)
	}
	if _, err := SaveDoc(dir, "01_RULES.md", []byte("世界规则：青石老隧道全长一千二百米。")); err != nil {
		t.Fatalf("SaveDoc rules failed: %v", err)
	}
	pin := true
	if err := UpdateDoc(dir, "00_STYLE_ANCHOR.md", nil, &pin); err != nil {
		t.Fatalf("UpdateDoc pin anchor failed: %v", err)
	}
	if err := UpdateDoc(dir, "01_RULES.md", nil, &pin); err != nil {
		t.Fatalf("UpdateDoc pin rules failed: %v", err)
	}

	anchor := BuildStyleAnchorContext(dir, 4000)
	if !strings.Contains(anchor, "风格样本：门半掩着") {
		t.Fatalf("expected style anchor doc in BuildStyleAnchorContext, got:\n%s", anchor)
	}
	pinned := BuildPinnedDocsContext(dir, 4000)
	if strings.Contains(pinned, "风格样本：门半掩着") {
		t.Fatalf("expected BuildPinnedDocsContext to skip style anchor doc to prevent duplicate injection")
	}
	if !strings.Contains(pinned, "青石老隧道全长一千二百米") {
		t.Fatalf("expected normal pinned doc in BuildPinnedDocsContext, got:\n%s", pinned)
	}
}

func TestBuiltinOldEditorTrimSkillAndNovelSamplingConfig(t *testing.T) {
	skills := LoadBuiltinSkills()
	var found *Skill
	for i := range skills {
		if skills[i].ID == "old-editor-trim" {
			found = &skills[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected builtin skill old-editor-trim to be loaded")
	}
	if found.Category != "polish" || found.Lang != "zh" || found.Source != "builtin" {
		t.Fatalf("unexpected old-editor-trim metadata: %+v", *found)
	}
	if strings.Contains(found.Content, "\x7e") {
		t.Fatalf("builtin skill old-editor-trim must not contain ASCII tilde")
	}

	temp := 0.85
	freq := 0.4
	pres := 0.3
	cfg := &config.APIConfig{
		Model: "base-model",
		Novel: &config.GenerationConfig{
			MaxTokens:        32000,
			Temperature:      &temp,
			FrequencyPenalty: &freq,
			PresencePenalty:  &pres,
		},
	}
	novelCfg := cfg.NovelConfig()
	if novelCfg.Temperature == nil || *novelCfg.Temperature != 0.85 {
		t.Fatalf("expected NovelConfig.Temperature=0.85, got %v", novelCfg.Temperature)
	}
	if novelCfg.FrequencyPenalty == nil || *novelCfg.FrequencyPenalty != 0.4 {
		t.Fatalf("expected NovelConfig.FrequencyPenalty=0.4, got %v", novelCfg.FrequencyPenalty)
	}
	if novelCfg.PresencePenalty == nil || *novelCfg.PresencePenalty != 0.3 {
		t.Fatalf("expected NovelConfig.PresencePenalty=0.3, got %v", novelCfg.PresencePenalty)
	}
	// Ensure pointer cloning prevents mutating original config.
	*novelCfg.Temperature = 0.2
	if *cfg.Novel.Temperature != 0.85 {
		t.Fatalf("mutating NovelConfig.Temperature mutated source APIConfig.Novel.Temperature")
	}
}

func TestStripTrailingMetaSectionsAndOutputGuard(t *testing.T) {
	proseBody := strings.Repeat("雨点砸在铁皮棚顶上，发出沉闷的响声。许安缩在车尾后方，盯着前方昏黄的隧道灯，指尖捏紧了冰凉的小刀。", 3) + "\n\n她没有发出任何声音。"

	fenced := proseBody + "\n\n……\n\n```md\n# 红线总结\n## 人设红线\n- 许安：22岁\n```"
	gotFenced := stripChapterMetaProse(fenced, "zh")
	if gotFenced != proseBody {
		t.Fatalf("expected fenced rubric block stripped verbatim;\ngot:  %q\nwant: %q", gotFenced, proseBody)
	}

	unfenced := "「等等……先别动。」\n\n" + proseBody + "\n\n## 自检清单\n1. 有限视角\n\n【修改说明】已补充细节"
	gotUnfenced := stripChapterMetaProse(unfenced, "zh")
	wantUnfenced := "「等等……先别动。」\n\n" + proseBody
	if gotUnfenced != wantUnfenced {
		t.Fatalf("expected unfenced checklist stripped while preserving dialogue ellipsis;\ngot:  %q\nwant: %q", gotUnfenced, wantUnfenced)
	}

	guardedZH := appendProseOutputGuard("参考红线内容", "zh")
	if !strings.HasSuffix(guardedZH, "正文最后一段写完后立即停止输出。") {
		t.Fatalf("unexpected ZH prose output guard: %q", guardedZH)
	}
	guardedEN := appendProseOutputGuard("Reference rules", "en")
	if !strings.HasSuffix(guardedEN, "Stop immediately after the final story paragraph.") {
		t.Fatalf("unexpected EN prose output guard: %q", guardedEN)
	}
}
