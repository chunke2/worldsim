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

type parsedArc struct {
	ID           int    `json:"id,omitempty"`
	Title        string `json:"title"`
	Goal         string `json:"goal"`
	ChapterCount int    `json:"chapter_count,omitempty"`
	StartCh      int    `json:"start_ch,omitempty"`
	EndCh        int    `json:"end_ch,omitempty"`
}

type parsedOutlinePayload struct {
	Title         string           `json:"title,omitempty"`
	StorySynopsis string           `json:"story_synopsis,omitempty"`
	Arcs          []parsedArc      `json:"arcs,omitempty"`
	Chapters      []OutlineChapter `json:"chapters,omitempty"`
}

type ParseOutlineResult struct {
	ParsedArcs     int `json:"parsed_arcs"`
	ParsedChapters int `json:"parsed_chapters"`
}

// ParseOutlineFileAction uses the configured LLM to parse an uploaded outline
// document into hierarchical Arcs (volumes) and/or ChapterState entries.
// mode can be "replace" (default when empty) or "append".
func ParseOutlineFileAction(ctx context.Context, apiCfg *config.APIConfig, cfg *config.Config, state *Progress, progressPath, rawText, mode string) (*ParseOutlineResult, error) {
	ctx = llm.WithSpan(ctx, "大纲解析")
	if err := llm.ValidateConfig(apiCfg); err != nil {
		return nil, err
	}
	rawText = strings.TrimSpace(rawText)
	if rawText == "" {
		return nil, fmt.Errorf("上传的大纲文件内容为空")
	}
	if state == nil {
		return nil, fmt.Errorf("项目进度未加载")
	}

	const maxRunes = 60000
	runes := []rune(rawText)
	if len(runes) > maxRunes {
		rawText = string(runes[:maxRunes])
	}

	targetWords := 2500
	if cfg != nil && cfg.Story.TargetWordsPerChapter > 0 {
		targetWords = cfg.Story.TargetWordsPerChapter
	}

	lang := i18n.LangZH
	if cfg != nil {
		lang = i18n.NormalizeLanguage(cfg.Language)
	}

	systemPrompt := fmt.Sprintf(`你是专业的小说大纲结构化解析器。请严格忠实于用户上传的大纲原文，区分「卷（Arc）」与「章（Chapter）」两个层级，将其解析为标准 JSON：
规则：
1. **绝对不要把“第X卷 / Volume X / 大阶段”当成单个章节**！
2. 如果原文是全书宏观路线图 / 分卷大纲（例如：第一卷～第六卷，每卷有阶段目标、核心矛盾、字数规划，但没有逐章细纲），请放入 "arcs" 数组，并将 "chapters" 留空 []。
   - 每卷填写 title（卷名）、goal（本卷核心剧情与目标，忠实保留原文细节）、chapter_count（若原文写了章数直接填；若原文写了本卷字数如“25-30万字”，按每章约 %d 字估算章数，如 100；若都没写默认填 80）。
3. 如果原文包含具体分章大纲（例如：第1章、第2章、第3章...），请逐章放入 "chapters" 数组；若同时也有分卷信息可一并填入 "arcs"。
4. 仅输出纯 JSON 对象（不要 Markdown 代码块），格式：
{"title":"书名（原文有则填，无则留空）","story_synopsis":"总梗概（原文有则填，无则留空）","arcs":[{"title":"卷名","goal":"本卷目标与剧情摘要","chapter_count":100}],"chapters":[{"num":1,"title":"章节标题","outline":"本章详细大纲"}]}`, targetWords)

	if lang == i18n.LangEN {
		systemPrompt = fmt.Sprintf(`You are a precise novel outline parser. Strictly distinguish Volumes ("arcs") from Chapters ("chapters"). Never turn a Volume/Part into a single Chapter. If the file is a multi-volume roadmap without chapter-by-chapter outlines, populate "arcs" (estimating chapter_count using ~%d words/chapter if word count is given, else 80) and leave "chapters" empty []. If it contains chapter-by-chapter outlines, populate "chapters". Output ONLY JSON: {"title":"","story_synopsis":"","arcs":[{"title":"","goal":"","chapter_count":80}],"chapters":[{"num":1,"title":"","outline":""}]}`, targetWords)
	}

	rawResp, err := llm.CallAPI(ctx, apiCfg, systemPrompt, rawText)
	if err != nil {
		return nil, err
	}

	cleaned := cleanJSONResponse(rawResp)
	var parsed parsedOutlinePayload
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("解析 AI 返回的大纲 JSON 失败: %w", err)
	}
	if len(parsed.Arcs) == 0 && len(parsed.Chapters) == 0 {
		return nil, fmt.Errorf("未能从文件中解析出任何分卷或章节大纲")
	}

	res := &ParseOutlineResult{}

	if len(parsed.Arcs) > 0 {
		nextID := 1
		nextStart := 1
		if mode == "append" && len(state.Arcs) > 0 {
			for _, a := range state.Arcs {
				if a.ID >= nextID {
					nextID = a.ID + 1
				}
				if a.EndCh >= nextStart {
					nextStart = a.EndCh + 1
				}
			}
		} else {
			state.Arcs = nil
		}
		for _, a := range parsed.Arcs {
			title := strings.TrimSpace(a.Title)
			if title == "" {
				title = fmt.Sprintf("第 %d 卷", nextID)
			}
			cnt := a.ChapterCount
			if cnt <= 0 && a.EndCh >= a.StartCh && a.StartCh > 0 {
				cnt = a.EndCh - a.StartCh + 1
			}
			if cnt <= 0 {
				cnt = 80
			}
			arc := Arc{
				ID:      nextID,
				Title:   title,
				Goal:    strings.TrimSpace(a.Goal),
				StartCh: nextStart,
				EndCh:   nextStart + cnt - 1,
			}
			state.Arcs = append(state.Arcs, arc)
			nextID++
			nextStart += cnt
			res.ParsedArcs++
		}
		if mode != "append" && len(parsed.Chapters) == 0 {
			state.Chapters = []ChapterState{}
			state.CurrentChapterIndex = 0
		}
	}

	if len(parsed.Chapters) > 0 {
		if mode == "append" && len(state.Chapters) > 0 {
			nextNum := state.Chapters[len(state.Chapters)-1].Num + 1
			for _, ch := range parsed.Chapters {
				title := strings.TrimSpace(ch.Title)
				if title == "" {
					title = fmt.Sprintf("第 %d 章", nextNum)
				}
				state.Chapters = append(state.Chapters, ChapterState{
					Num:     nextNum,
					Title:   title,
					Outline: strings.TrimSpace(ch.Outline),
					Status:  StatusPending,
				})
				nextNum++
				res.ParsedChapters++
			}
		} else {
			newChapters := make([]ChapterState, 0, len(parsed.Chapters))
			for idx, ch := range parsed.Chapters {
				num := ch.Num
				if num <= 0 {
					num = idx + 1
				}
				title := strings.TrimSpace(ch.Title)
				if title == "" {
					title = fmt.Sprintf("第 %d 章", num)
				}
				newChapters = append(newChapters, ChapterState{
					Num:     num,
					Title:   title,
					Outline: strings.TrimSpace(ch.Outline),
					Status:  StatusPending,
				})
				res.ParsedChapters++
			}
			state.Chapters = newChapters
			state.CurrentChapterIndex = 0
		}
	}

	if state.Phase == "" {
		state.Phase = "outline"
	}
	if strings.TrimSpace(state.Title) == "" && strings.TrimSpace(parsed.Title) != "" {
		state.Title = strings.TrimSpace(parsed.Title)
	}
	if strings.TrimSpace(state.StorySynopsis) == "" && strings.TrimSpace(parsed.StorySynopsis) != "" {
		state.StorySynopsis = strings.TrimSpace(parsed.StorySynopsis)
	}

	if err := SaveProgress(progressPath, state); err != nil {
		return nil, fmt.Errorf("保存大纲失败: %w", err)
	}
	return res, nil
}

// UpdateArcMeta updates a volume's title and goal (volume outline).
func UpdateArcMeta(state *Progress, progressPath string, arcID int, title, goal string) error {
	if state == nil {
		return fmt.Errorf("项目进度未加载")
	}
	ai := ArcIndexByID(state, arcID)
	if ai < 0 {
		return fmt.Errorf("卷 %d 不存在", arcID)
	}
	if strings.TrimSpace(title) != "" {
		state.Arcs[ai].Title = strings.TrimSpace(title)
	}
	state.Arcs[ai].Goal = strings.TrimSpace(goal)
	return SaveProgress(progressPath, state)
}

// ParseArcFileAction parses an uploaded volume outline file directly into the
// target arc: updates the arc's goal/outline if present, populates chapters
// starting at arc.StartCh, and adjusts arc.EndCh (shifting later empty arcs).
func ParseArcFileAction(ctx context.Context, apiCfg *config.APIConfig, cfg *config.Config, state *Progress, progressPath string, arcID int, rawText string) (int, error) {
	ctx = llm.WithSpan(ctx, "分卷大纲解析")
	if err := llm.ValidateConfig(apiCfg); err != nil {
		return 0, err
	}
	if state == nil {
		return 0, fmt.Errorf("项目进度未加载")
	}
	ai := ArcIndexByID(state, arcID)
	if ai < 0 {
		return 0, fmt.Errorf("卷 %d 不存在", arcID)
	}
	arc := &state.Arcs[ai]
	for _, ch := range arcChapters(state, arc) {
		if ch.Status != StatusPending {
			return 0, fmt.Errorf("第 %d 卷内存在已确认或写作中的章节，不能直接覆盖", ai+1)
		}
	}

	rawText = strings.TrimSpace(rawText)
	if rawText == "" {
		return 0, fmt.Errorf("上传的文件内容为空")
	}
	const maxRunes = 60000
	runes := []rune(rawText)
	if len(runes) > maxRunes {
		rawText = string(runes[:maxRunes])
	}

	systemPrompt := fmt.Sprintf(`你是专业的小说分卷大纲解析器。用户正在为第 %d 卷《%s》上传分卷大纲文件，请忠实解析原文：
1. 如果原文有本卷总览/主线/核心冲突说明，提炼到 "volume_goal"（若原文没有则留空）。
2. 将原文中的每一章或每个剧情节点拆解为 "chapters" 数组（忠实保留原文剧情要点、出场人物与伏笔）。
3. 仅输出纯 JSON 对象（不要 Markdown 代码块）：
{"volume_goal":"本卷总纲（可选）","chapters":[{"num":1,"title":"章节标题","outline":"本章大纲"}]}`, ai+1, arc.Title)

	rawResp, err := llm.CallAPI(ctx, apiCfg, systemPrompt, rawText)
	if err != nil {
		return 0, err
	}
	cleaned := cleanJSONResponse(rawResp)
	var parsed struct {
		VolumeGoal string           `json:"volume_goal,omitempty"`
		Chapters   []OutlineChapter `json:"chapters"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return 0, fmt.Errorf("解析 AI 返回的分卷 JSON 失败: %w", err)
	}
	if len(parsed.Chapters) == 0 && strings.TrimSpace(parsed.VolumeGoal) == "" {
		return 0, fmt.Errorf("未能从文件中解析出本卷大纲或章节")
	}

	if strings.TrimSpace(parsed.VolumeGoal) != "" {
		arc.Goal = strings.TrimSpace(parsed.VolumeGoal)
	}

	if len(parsed.Chapters) > 0 {
		oldStart := arc.StartCh
		oldEnd := arc.EndCh
		newEnd := oldStart + len(parsed.Chapters) - 1
		delta := newEnd - oldEnd

		kept := make([]ChapterState, 0, len(state.Chapters)+len(parsed.Chapters))
		for _, ch := range state.Chapters {
			if ch.Num < oldStart || ch.Num > oldEnd {
				kept = append(kept, ch)
			}
		}
		for idx, oc := range parsed.Chapters {
			num := oldStart + idx
			title := strings.TrimSpace(oc.Title)
			if title == "" {
				title = fmt.Sprintf("第 %d 章", num)
			}
			kept = append(kept, ChapterState{
				Num:     num,
				Title:   title,
				Outline: strings.TrimSpace(oc.Outline),
				Status:  StatusPending,
			})
		}
		arc.EndCh = newEnd
		if delta != 0 {
			for j := ai + 1; j < len(state.Arcs); j++ {
				if len(arcChapters(state, &state.Arcs[j])) == 0 {
					state.Arcs[j].StartCh += delta
					state.Arcs[j].EndCh += delta
				}
			}
		}
		sortChaptersByNum(kept)
		state.Chapters = kept
	}

	if err := SaveProgress(progressPath, state); err != nil {
		return 0, fmt.Errorf("保存分卷大纲失败: %w", err)
	}
	return len(parsed.Chapters), nil
}
