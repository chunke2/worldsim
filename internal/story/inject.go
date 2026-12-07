package story

import (
	"fmt"
	"strings"
	"worldsim/internal/i18n"
)

// Helper functions that produce language-specific text fragments injected
// into prompt templates. These are NOT the prompt templates themselves
// (those live in prompts.go / prompts_en.go) — these are the runtime
// context blocks built from project state.

// buildOutlineConstraintsForLang returns the "全书章节脉络" reverse-constraint block
// in the requested language.
func buildOutlineConstraintsForLang(state *Progress, idx int, lang string) string {
	var past, future strings.Builder
	// Arc-aware compression: chapters inside a summarized arc collapse to one
	// arc-summary line, so 1000-chapter books don't inject every past outline.
	summarized := func(num int) *Arc {
		arc := arcForChapterNum(state, num)
		if arc != nil && arc.Summary != "" {
			return arc
		}
		return nil
	}
	var lastArc *Arc
	for i := 0; i < idx && i < len(state.Chapters); i++ {
		ch := state.Chapters[i]
		if arc := summarized(ch.Num); arc != nil {
			if arc != lastArc {
				if i18n.NormalizeLanguage(lang) == i18n.LangEN {
					past.WriteString(fmt.Sprintf("[Arc \"%s\" (ch.%d-%d) summary] %s\n", arc.Title, arc.StartCh, arc.EndCh, arc.Summary))
				} else {
					past.WriteString(fmt.Sprintf("【《%s》卷（第%d-%d章）卷摘要】%s\n", arc.Title, arc.StartCh, arc.EndCh, arc.Summary))
				}
				lastArc = arc
			}
			continue
		}
		if strings.TrimSpace(ch.Outline) == "" {
			continue
		}
		past.WriteString(formatChapterLine(ch.Num, ch.Title, ch.Outline, lang))
	}
	end := idx + 1 + futureOutlineWindow
	if end > len(state.Chapters) {
		end = len(state.Chapters)
	}
	for i := idx + 1; i < end; i++ {
		ch := state.Chapters[i]
		if strings.TrimSpace(ch.Outline) == "" {
			continue
		}
		future.WriteString(formatChapterLine(ch.Num, ch.Title, ch.Outline, lang))
	}
	if past.Len() == 0 && future.Len() == 0 {
		return ""
	}
	var sb strings.Builder
	if i18n.NormalizeLanguage(lang) == i18n.LangEN {
		sb.WriteString("[Full-novel chapter arc (reverse constraint, must be obeyed strictly)]\n")
		if future.Len() > 0 {
			sb.WriteString("- Upcoming chapters — the following character debuts, first meetings, identity reveals etc. are already assigned to specific later chapters. This chapter MUST NOT make them happen early, nor hint at or spoil them:\n")
			sb.WriteString(future.String())
		}
		if past.Len() > 0 {
			sb.WriteString("- Already happened — the events below have already occurred. This chapter must not re-enact them as new events (especially one-time events like first meetings or identity reveals — only continue them as established facts):\n")
			sb.WriteString(past.String())
		}
	} else {
		sb.WriteString("【全书章节脉络（反向约束，必须严格遵守）】\n")
		if future.Len() > 0 {
			sb.WriteString("◆ 后续章节安排——以下人物登场、初遇、身份揭示等事件已安排在对应章节，本章严禁提前发生，也不得以任何形式暗示或剧透：\n")
			sb.WriteString(future.String())
		}
		if past.Len() > 0 {
			sb.WriteString("◆ 前文已发生——以下事件已经发生，本章不得将其作为新事件重复发生（尤其是初次见面、身份揭示等一次性事件，只能作为既成事实延续）：\n")
			sb.WriteString(past.String())
		}
	}
	sb.WriteString("\n")
	return sb.String()
}

func formatChapterLine(num int, title, outline, lang string) string {
	if i18n.NormalizeLanguage(lang) == i18n.LangEN {
		return fmt.Sprintf("Chapter %d \"%s\": %s\n", num, title, outline)
	}
	return fmt.Sprintf("第%d章《%s》：%s\n", num, title, outline)
}

func buildPreviousChapterTailForLang(state *Progress, idx int, lang string) string {
	if idx <= 0 || idx >= len(state.Chapters) {
		return ""
	}
	prev := state.Chapters[idx-1]
	if prev.Content == "" {
		return ""
	}
	tail := tailAtParagraph(prev.Content, prevTailMaxRunes)
	if tail == "" {
		return ""
	}
	if i18n.NormalizeLanguage(lang) == i18n.LangEN {
		return fmt.Sprintf("[Previous chapter ending (for seamless scene/mood continuation only — do NOT recap or rewrite)]\n%s\n\n", tail)
	}
	return fmt.Sprintf("【上一章结尾原文（仅供无缝承接场景与情绪，禁止复述或改写）】\n%s\n\n", tail)
}

func buildHistorySummaryForLang(state *Progress, idx int, lang string) string {
	startIdx := 0
	if idx > 5 {
		startIdx = idx - 5
	}
	var history string
	for i := startIdx; i < idx; i++ {
		if state.Chapters[i].Summary != "" {
			if i18n.NormalizeLanguage(lang) == i18n.LangEN {
				history += fmt.Sprintf("[Chapter %d summary]: %s\n", state.Chapters[i].Num, state.Chapters[i].Summary)
			} else {
				history += fmt.Sprintf("[第%d章摘要]: %s\n", state.Chapters[i].Num, state.Chapters[i].Summary)
			}
		}
	}
	if history == "" {
		if i18n.NormalizeLanguage(lang) == i18n.LangEN {
			history = "This is the opening of the story; no prior context."
		} else {
			history = "当前为故事开端，无历史前情。"
		}
	}
	return history
}

func buildCharNameByID(settings *ProjectSettings) map[string]string {
	m := make(map[string]string)
	if settings == nil {
		return m
	}
	for _, c := range settings.Characters {
		if c.ID != "" && c.Name != "" {
			m[c.ID] = c.Name
		}
	}
	return m
}

func matchesTagList(text, tags string) bool {
	if text == "" || tags == "" {
		return false
	}
	parts := strings.FieldsFunc(tags, func(r rune) bool {
		switch r {
		case ',', '，', '、', ';', '；', '/':
			return true
		default:
			return false
		}
	})
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && strings.Contains(text, p) {
			return true
		}
	}
	return false
}

// buildCharacterContextForLang returns structured character details injected into writing prompts.
func buildCharacterContextForLang(settings *ProjectSettings, chapterOutline, lang string) string {
	var sb strings.Builder

	if settings != nil && len(settings.Characters) > 0 {
		var relevant []Character
		for _, c := range settings.Characters {
			if strings.Contains(chapterOutline, StripNameMarks(c.Name)) {
				relevant = append(relevant, c)
			}
		}
		if len(relevant) == 0 {
			relevant = settings.Characters
		}

		en := i18n.NormalizeLanguage(lang) == i18n.LangEN
		selectedIDs := make(map[string]bool, len(relevant))
		selectedNames := make(map[string]bool, len(relevant))
		for _, c := range relevant {
			if c.ID != "" {
				selectedIDs[c.ID] = true
			}
			if c.Name != "" {
				selectedNames[StripNameMarks(c.Name)] = true
			}
			sb.WriteString(fmt.Sprintf("【%s】", c.Name))
			if c.Age != "" {
				if en {
					sb.WriteString(fmt.Sprintf(" Age: %s", c.Age))
				} else {
					sb.WriteString(fmt.Sprintf(" 年龄:%s", c.Age))
				}
			}
			sb.WriteString("\n")
			write := func(label, val string) {
				if val == "" {
					return
				}
				sb.WriteString(fmt.Sprintf("  %s: %s\n", label, val))
			}
			if en {
				write("Appearance", c.Appearance)
				write("Personality", c.Personality)
				write("Background", c.Background)
				write("Motivation", c.Motivation)
				write("Abilities", c.Abilities)
				write("Notes", c.Notes)
			} else {
				write("外貌", c.Appearance)
				write("性格", c.Personality)
				write("背景", c.Background)
				write("动机", c.Motivation)
				write("能力", c.Abilities)
				write("备注", c.Notes)
			}
			sb.WriteString("\n")
		}

		if len(settings.Relations) > 0 {
			charNames := buildCharNameByID(settings)
			var relLines []string
			for _, r := range settings.Relations {
				srcMatch := selectedIDs[r.SourceID] || selectedNames[StripNameMarks(r.SourceID)]
				tgtMatch := selectedIDs[r.TargetID] || selectedNames[StripNameMarks(r.TargetID)]
				if !srcMatch && !tgtMatch {
					continue
				}
				srcName := charNames[r.SourceID]
				if srcName == "" {
					srcName = r.SourceID
				}
				tgtName := charNames[r.TargetID]
				if tgtName == "" {
					tgtName = r.TargetID
				}
				relLines = append(relLines, fmt.Sprintf("- %s → %s: %s", srcName, tgtName, r.Label))
			}
			if len(relLines) > 0 {
				if en {
					sb.WriteString("[Character relations]\n")
				} else {
					sb.WriteString("【相关人物关系】\n")
				}
				for _, l := range relLines {
					sb.WriteString(l + "\n")
				}
				sb.WriteString("\n")
			}
		}
	}

	if derived := buildOutlineDerivedCharacterContext(chapterOutline, settings, lang); derived != "" {
		sb.WriteString(derived)
	}
	return sb.String()
}

func buildWorldviewContextForLang(settings *ProjectSettings, chapterOutline, lang string) string {
	if settings == nil {
		return ""
	}

	en := i18n.NormalizeLanguage(lang) == i18n.LangEN
	var sb strings.Builder

	if len(settings.Worldview) > 0 {
		var alwaysRules, otherEntries, matchedOthers []WorldviewEntry
		for _, w := range settings.Worldview {
			if w.Category == "rule" {
				alwaysRules = append(alwaysRules, w)
				continue
			}
			otherEntries = append(otherEntries, w)
			if strings.Contains(chapterOutline, w.Name) || strings.Contains(chapterOutline, w.Category) || matchesTagList(chapterOutline, w.Tags) {
				matchedOthers = append(matchedOthers, w)
			}
		}
		if len(matchedOthers) == 0 {
			matchedOthers = otherEntries
		}
		relevant := make([]WorldviewEntry, 0, len(alwaysRules)+len(matchedOthers))
		relevant = append(relevant, alwaysRules...)
		relevant = append(relevant, matchedOthers...)
		for _, w := range relevant {
			sb.WriteString(fmt.Sprintf("【%s】(%s)\n  %s\n\n", w.Name, w.Category, w.Description))
		}
	}

	if len(settings.Organizations) > 0 {
		charNames := buildCharNameByID(settings)
		var relevantOrgs []Organization
		for _, o := range settings.Organizations {
			if strings.Contains(chapterOutline, o.Name) {
				relevantOrgs = append(relevantOrgs, o)
			}
		}
		if len(relevantOrgs) == 0 {
			relevantOrgs = settings.Organizations
		}
		for _, o := range relevantOrgs {
			var resolvedMembers []string
			for _, m := range o.Members {
				if name := charNames[m]; name != "" {
					resolvedMembers = append(resolvedMembers, name)
				} else {
					resolvedMembers = append(resolvedMembers, m)
				}
			}
			if en {
				sb.WriteString(fmt.Sprintf("[Organization: %s] (%s)\n  %s\n", o.Name, o.Type, o.Description))
				if len(resolvedMembers) > 0 {
					sb.WriteString(fmt.Sprintf("  Members: %s\n", strings.Join(resolvedMembers, ", ")))
				}
			} else {
				sb.WriteString(fmt.Sprintf("【组织:%s】(%s)\n  %s\n", o.Name, o.Type, o.Description))
				if len(resolvedMembers) > 0 {
					sb.WriteString(fmt.Sprintf("  成员: %s\n", strings.Join(resolvedMembers, ", ")))
				}
			}
			sb.WriteString("\n")
		}
	}

	if len(settings.Scenes) > 0 && chapterOutline != "" {
		for _, s := range settings.Scenes {
			matched := (StripNameMarks(s.Name) != "" && strings.Contains(chapterOutline, StripNameMarks(s.Name))) ||
				(s.ArcRef != "" && strings.Contains(chapterOutline, s.ArcRef)) ||
				matchesTagList(chapterOutline, s.Tags)
			if !matched {
				continue
			}
			if en {
				if s.Tier != "" {
					sb.WriteString(fmt.Sprintf("[Scene / Domain: %s] (%s)\n", s.Name, s.Tier))
				} else {
					sb.WriteString(fmt.Sprintf("[Scene / Domain: %s]\n", s.Name))
				}
				if s.ArcRef != "" {
					sb.WriteString(fmt.Sprintf("  Arc Ref: %s\n", s.ArcRef))
				}
				if s.Scale != "" {
					sb.WriteString(fmt.Sprintf("  Layout: %s\n", s.Scale))
				}
				if s.Rules != "" {
					sb.WriteString(fmt.Sprintf("  Rules & Exit: %s\n", s.Rules))
				}
				if s.Entities != "" {
					sb.WriteString(fmt.Sprintf("  Entities: %s\n", s.Entities))
				}
				if s.Rewards != "" {
					sb.WriteString(fmt.Sprintf("  Rewards: %s\n", s.Rewards))
				}
				if s.Notes != "" {
					sb.WriteString(fmt.Sprintf("  Notes: %s\n", s.Notes))
				}
			} else {
				if s.Tier != "" {
					sb.WriteString(fmt.Sprintf("【副本/核心场景:%s】(%s)\n", s.Name, s.Tier))
				} else {
					sb.WriteString(fmt.Sprintf("【副本/核心场景:%s】\n", s.Name))
				}
				if s.ArcRef != "" {
					sb.WriteString(fmt.Sprintf("  关联卷章: %s\n", s.ArcRef))
				}
				if s.Scale != "" {
					sb.WriteString(fmt.Sprintf("  空间与结构: %s\n", s.Scale))
				}
				if s.Rules != "" {
					sb.WriteString(fmt.Sprintf("  核心规则与出口: %s\n", s.Rules))
				}
				if s.Entities != "" {
					sb.WriteString(fmt.Sprintf("  怪物与关键角色: %s\n", s.Entities))
				}
				if s.Rewards != "" {
					sb.WriteString(fmt.Sprintf("  产出与资源: %s\n", s.Rewards))
				}
				if s.Notes != "" {
					sb.WriteString(fmt.Sprintf("  备注与红线: %s\n", s.Notes))
				}
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

// buildMemoryForLang renders the memory block for injection into writing/fact-check prompts.
func buildMemoryForLang(state *Progress, idx int, lang string) string {
	if len(state.MemoryEntries) == 0 {
		return ""
	}
	en := i18n.NormalizeLanguage(lang) == i18n.LangEN
	var sb strings.Builder
	if en {
		sb.WriteString("【Story Memory — long-term narrative details from earlier chapters】\n")
	} else {
		sb.WriteString("【叙事记忆——早期章节的关键叙事细节】\n")
	}
	for _, m := range state.MemoryEntries {
		snippet := extractSnippet(state, m.Chapter, m.Position, 100)
		if snippet != "" {
			if en {
				sb.WriteString(fmt.Sprintf("[Ch.%d] %s (original: \"%s\")\n", m.Chapter, m.Content, snippet))
			} else {
				sb.WriteString(fmt.Sprintf("[第%d章] %s（原文：「%s」）\n", m.Chapter, m.Content, snippet))
			}
		} else {
			if en {
				sb.WriteString(fmt.Sprintf("[Ch.%d] %s\n", m.Chapter, m.Content))
			} else {
				sb.WriteString(fmt.Sprintf("[第%d章] %s\n", m.Chapter, m.Content))
			}
		}
	}
	return sb.String()
}

// extractSnippet extracts approximately maxRunes characters from the chapter content
// starting at the given paragraph position (1-indexed, split by double newlines).
func extractSnippet(state *Progress, chapterNum, position, maxRunes int) string {
	if position <= 0 || chapterNum <= 0 {
		return ""
	}
	for i := range state.Chapters {
		if state.Chapters[i].Num == chapterNum {
			content := state.Chapters[i].Content
			if content == "" {
				return ""
			}
			paragraphs := strings.Split(content, "\n\n")
			if len(paragraphs) <= 1 && strings.Contains(content, "\n") {
				paragraphs = strings.Split(content, "\n")
			}
			idx := position - 1
			if idx < 0 || idx >= len(paragraphs) {
				return ""
			}
			para := strings.TrimSpace(paragraphs[idx])
			runes := []rune(para)
			if len(runes) > maxRunes {
				return string(runes[:maxRunes]) + "…"
			}
			return para
		}
	}
	return ""
}

// formatMemoryForUpdatePrompt renders the existing memory list for the memory update prompt.
func formatMemoryForUpdatePrompt(entries []MemoryEntry, lang string) string {
	if len(entries) == 0 {
		if i18n.NormalizeLanguage(lang) == i18n.LangEN {
			return "(empty — no memories yet)"
		}
		return "（空——尚无记忆）"
	}
	en := i18n.NormalizeLanguage(lang) == i18n.LangEN
	var sb strings.Builder
	for _, m := range entries {
		if en {
			sb.WriteString(fmt.Sprintf("#%d [%s] Ch.%d: %s\n", m.ID, m.Category, m.Chapter, m.Content))
		} else {
			sb.WriteString(fmt.Sprintf("#%d [%s] 第%d章: %s\n", m.ID, m.Category, m.Chapter, m.Content))
		}
	}
	return sb.String()
}

// formatActiveForeshadowsForChapterLang renders the "active foreshadows" block in the requested language.
func formatActiveForeshadowsForChapterLang(foreshadows []Foreshadow, chapterNum int, lang string) string {
	var active []Foreshadow
	var overdue []Foreshadow

	for _, fs := range foreshadows {
		if chapterNum > 0 && fs.PlantChapter > chapterNum {
			continue
		}
		if fs.Status == ForeshadowPlanted || fs.Status == ForeshadowProgressing {
			active = append(active, fs)
			if fs.TargetChapter > 0 && chapterNum >= fs.TargetChapter {
				overdue = append(overdue, fs)
			}
		}
	}
	if len(active) == 0 {
		return ""
	}

	en := i18n.NormalizeLanguage(lang) == i18n.LangEN
	var sb strings.Builder
	if en {
		sb.WriteString("[Active foreshadows (you must advance or pay them off when writing)]\n")
	} else {
		sb.WriteString("【活跃伏笔（写作时必须注意推进或回收）】\n")
	}

	for _, fs := range active {
		if en {
			sb.WriteString(fmt.Sprintf("#%d \"%s\" [planted in chapter %d", fs.ID, fs.Name, fs.PlantChapter))
			if fs.TargetChapter > 0 {
				sb.WriteString(fmt.Sprintf(", expected payoff chapter %d", fs.TargetChapter))
			}
			sb.WriteString("]\n")
			sb.WriteString(fmt.Sprintf("   Description: %s\n", fs.Description))
		} else {
			sb.WriteString(fmt.Sprintf("#%d \"%s\" [第%d章埋设", fs.ID, fs.Name, fs.PlantChapter))
			if fs.TargetChapter > 0 {
				sb.WriteString(fmt.Sprintf("，预计第%d章回收", fs.TargetChapter))
			}
			sb.WriteString("]\n")
			sb.WriteString(fmt.Sprintf("   描述: %s\n", fs.Description))
		}

		if len(fs.Events) > 0 {
			if en {
				sb.WriteString("   Progress so far:\n")
				for _, ev := range fs.Events {
					sb.WriteString(fmt.Sprintf("   - Chapter %d: %s\n", ev.Chapter, ev.Note))
				}
			} else {
				sb.WriteString("   已有进展:\n")
				for _, ev := range fs.Events {
					sb.WriteString(fmt.Sprintf("   - 第%d章: %s\n", ev.Chapter, ev.Note))
				}
			}
		}

		isOverdue := false
		for _, od := range overdue {
			if od.ID == fs.ID {
				isOverdue = true
				break
			}
		}

		if chapterNum > 0 && fs.PlantChapter == chapterNum {
			if en {
				sb.WriteString("   → Scheduled plant chapter; weave this foreshadow in naturally.\n")
			} else {
				sb.WriteString("   → 本章为计划埋设点，须自然埋下此伏笔。\n")
			}
		}

		if isOverdue {
			if en {
				sb.WriteString(fmt.Sprintf("   ⚠️ This foreshadow is past its expected payoff chapter (%d); this chapter should prioritise paying it off.\n", fs.TargetChapter))
			} else {
				sb.WriteString(fmt.Sprintf("   ⚠️ 该伏笔已超过预计回收章节（第%d章），本章应优先考虑回收\n", fs.TargetChapter))
			}
		} else if fs.TargetChapter > 0 && chapterNum >= fs.TargetChapter-2 {
			if en {
				sb.WriteString(fmt.Sprintf("   → Approaching the expected payoff (chapter %d); start closing it.\n", fs.TargetChapter))
			} else {
				sb.WriteString(fmt.Sprintf("   → 接近预计回收节点（第%d章），可开始收束\n", fs.TargetChapter))
			}
		}

		sb.WriteString("\n")
	}

	return sb.String()
}

// formatForeshadowsForPromptLang renders the foreshadow list given to the update tracker.
func formatForeshadowsForPromptLang(foreshadows []Foreshadow, lang string) string {
	if len(foreshadows) == 0 {
		if i18n.NormalizeLanguage(lang) == i18n.LangEN {
			return "(none)"
		}
		return "无"
	}

	en := i18n.NormalizeLanguage(lang) == i18n.LangEN
	var sb strings.Builder
	for _, fs := range foreshadows {
		sb.WriteString(fmt.Sprintf("#%d [%s] %s\n", fs.ID, fs.Status, fs.Name))
		if en {
			sb.WriteString(fmt.Sprintf("   Description: %s\n", fs.Description))
			sb.WriteString(fmt.Sprintf("   Planted at: chapter %d", fs.PlantChapter))
			if fs.TargetChapter > 0 {
				sb.WriteString(fmt.Sprintf(", expected payoff: chapter %d", fs.TargetChapter))
			}
		} else {
			sb.WriteString(fmt.Sprintf("   描述: %s\n", fs.Description))
			sb.WriteString(fmt.Sprintf("   埋设于: 第%d章", fs.PlantChapter))
			if fs.TargetChapter > 0 {
				sb.WriteString(fmt.Sprintf("，预计回收: 第%d章", fs.TargetChapter))
			}
		}
		sb.WriteString("\n")

		if len(fs.Events) > 0 {
			if en {
				sb.WriteString("   Progress so far:\n")
				for _, ev := range fs.Events {
					sb.WriteString(fmt.Sprintf("   - Chapter %d: %s\n", ev.Chapter, ev.Note))
				}
			} else {
				sb.WriteString("   已有进展:\n")
				for _, ev := range fs.Events {
					sb.WriteString(fmt.Sprintf("   - 第%d章: %s\n", ev.Chapter, ev.Note))
				}
			}
		}

		if fs.Resolution != "" {
			if en {
				sb.WriteString(fmt.Sprintf("   Resolution: %s\n", fs.Resolution))
			} else {
				sb.WriteString(fmt.Sprintf("   回收方式: %s\n", fs.Resolution))
			}
		}

		sb.WriteString("\n")
	}

	return sb.String()
}
