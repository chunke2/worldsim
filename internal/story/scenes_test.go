package story

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScenePersistenceAndIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	ps := &ProjectSettings{}
	id1 := ps.NextSceneID()
	if id1 != "s_1" {
		t.Fatalf("first NextSceneID = %q, want s_1", id1)
	}
	ps.Scenes = append(ps.Scenes, Scene{
		ID:       id1,
		Name:     "青石老隧道",
		Tier:     "一阶 · 灰域",
		ArcRef:   "第一卷第一幕",
		Scale:    "480米立体大堵车",
		Rules:    "24h出口在西侧250米废弃支洞",
		Entities: "寻噪盲影、泵井电骸",
		Rewards:  "04号铜牌、一阶灰雾核",
		Tags:     "老隧道,水泵室",
		Notes:    "纯自然生成",
	})
	if err := SaveProjectSettings(path, ps); err != nil {
		t.Fatalf("SaveProjectSettings: %v", err)
	}

	loaded, err := LoadProjectSettings(path)
	if err != nil {
		t.Fatalf("LoadProjectSettings: %v", err)
	}
	if len(loaded.Scenes) != 1 || loaded.Scenes[0].Name != "青石老隧道" {
		t.Fatalf("loaded scenes mismatch: %+v", loaded.Scenes)
	}
	if id2 := loaded.NextSceneID(); id2 != "s_2" {
		t.Fatalf("second NextSceneID = %q, want s_2", id2)
	}
}

func TestBuildWorldviewContextSelectiveSceneInjection(t *testing.T) {
	ps := &ProjectSettings{
		Scenes: []Scene{
			{
				ID:     "s_1",
				Name:   "青石老隧道",
				Tier:   "一阶 · 灰域",
				ArcRef: "第一卷第一幕",
				Rules:  "东250m水泵室藏锚物，西250m支洞24h显现出口",
				Tags:   "水泵室,寻噪盲影",
			},
			{
				ID:     "s_2",
				Name:   "永延枢纽站",
				Tier:   "四阶 · 黑域",
				ArcRef: "第四至五卷",
				Rules:  "360:1特异流速，每日06:00环境复原",
				Tags:   "母钟摆,恒时调度员",
			},
		},
	}

	// 1. Match by tag / name -> injects matched scene only
	ctx := buildWorldviewContextForLang(ps, "许安与季沉摸进水泵室争夺铜牌", "zh")
	if !strings.Contains(ctx, "青石老隧道") {
		t.Fatalf("expected matched scene 青石老隧道 in context, got:\n%s", ctx)
	}
	if strings.Contains(ctx, "永延枢纽站") {
		t.Fatalf("unexpected late-game scene 永延枢纽站 leaked into early chapter:\n%s", ctx)
	}

	// 2. No match -> must NOT inject any scene (zero fallback bloat/spoilers)
	ctxNone := buildWorldviewContextForLang(ps, "许安在出租屋吃面休息", "zh")
	if strings.Contains(ctxNone, "青石老隧道") || strings.Contains(ctxNone, "永延枢纽站") {
		t.Fatalf("expected no scenes when outline matches none, got:\n%s", ctxNone)
	}

	// 3. Match by ArcRef in English
	ctxArc := buildWorldviewContextForLang(ps, "Chapter set in 第四至五卷 hub", "en")
	if !strings.Contains(ctxArc, "[Scene / Domain: 永延枢纽站]") {
		t.Fatalf("expected ArcRef matched scene in EN output, got:\n%s", ctxArc)
	}
}
