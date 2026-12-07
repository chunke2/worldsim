package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"worldsim/internal/attach"
	"worldsim/internal/story"
)

func (h *Handlers) GetCodex(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	c, err := story.LoadCodex(h.projectDir())
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PostCodexParseFile(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	if err := r.ParseMultipartForm(attach.MaxBytes * 4); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "解析上传文件失败"})
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请至少选择一个文件"})
		return
	}
	var parts []string
	for _, header := range files {
		f, err := header.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, attach.MaxBytes+1))
		f.Close()
		if err != nil || len(data) > attach.MaxBytes {
			continue
		}
		if text, ok := attach.ExtractText(header.Filename, data); ok {
			parts = append(parts, fmt.Sprintf("【文件：%s】\n%s", header.Filename, text))
		}
	}
	if len(parts) == 0 {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未能从文件中提取有效文本"})
		return
	}
	scope := r.FormValue("scope")
	c, res, err := story.ParseCodexFileAction(r.Context(), h.apiCfg, h.cfg, h.projectDir(), strings.Join(parts, "\n\n"), scope)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"codex": c, "result": res})
}

func (h *Handlers) PostCodexGlossary(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	var req story.GlossaryEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Term) == "" || strings.TrimSpace(req.Definition) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "术语名和定义不能为空"})
		return
	}
	c, err := story.LoadCodex(h.projectDir())
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	req.ID = c.NextID("g")
	c.Glossary = append(c.Glossary, req)
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PutCodexGlossary(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	var req story.GlossaryEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Term) == "" || strings.TrimSpace(req.Definition) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "术语名和定义不能为空"})
		return
	}
	c, err := story.LoadCodex(h.projectDir())
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for i := range c.Glossary {
		if c.Glossary[i].ID == id {
			req.ID = id
			c.Glossary[i] = req
			_ = story.SaveCodex(h.projectDir(), c)
			h.writeJSON(w, http.StatusOK, c)
			return
		}
	}
	h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "条目不存在"})
}

func (h *Handlers) DeleteCodexGlossary(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	c, _ := story.LoadCodex(h.projectDir())
	out := c.Glossary[:0]
	for _, g := range c.Glossary {
		if g.ID != id {
			out = append(out, g)
		}
	}
	c.Glossary = out
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PostCodexPower(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	var req story.PowerRank
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "阶位名称不能为空"})
		return
	}
	c, _ := story.LoadCodex(h.projectDir())
	if req.Order <= 0 {
		req.Order = len(c.PowerRanks) + 1
	}
	req.ID = c.NextID("p")
	c.PowerRanks = append(c.PowerRanks, req)
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PutCodexPower(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	var req story.PowerRank
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "阶位名称不能为空"})
		return
	}
	c, _ := story.LoadCodex(h.projectDir())
	for i := range c.PowerRanks {
		if c.PowerRanks[i].ID == id {
			req.ID = id
			c.PowerRanks[i] = req
			_ = story.SaveCodex(h.projectDir(), c)
			h.writeJSON(w, http.StatusOK, c)
			return
		}
	}
	h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "条目不存在"})
}

func (h *Handlers) DeleteCodexPower(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	c, _ := story.LoadCodex(h.projectDir())
	out := c.PowerRanks[:0]
	for _, p := range c.PowerRanks {
		if p.ID != id {
			out = append(out, p)
		}
	}
	c.PowerRanks = out
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PostCodexAbility(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	var req story.AbilityEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Effect) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "名称和效果不能为空"})
		return
	}
	if req.Kind == "" {
		req.Kind = "ability"
	}
	c, _ := story.LoadCodex(h.projectDir())
	req.ID = c.NextID("a")
	c.Abilities = append(c.Abilities, req)
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PutCodexAbility(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	var req story.AbilityEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Effect) == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "名称和效果不能为空"})
		return
	}
	c, _ := story.LoadCodex(h.projectDir())
	for i := range c.Abilities {
		if c.Abilities[i].ID == id {
			req.ID = id
			c.Abilities[i] = req
			_ = story.SaveCodex(h.projectDir(), c)
			h.writeJSON(w, http.StatusOK, c)
			return
		}
	}
	h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "条目不存在"})
}

func (h *Handlers) DeleteCodexAbility(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	id := r.PathValue("id")
	c, _ := story.LoadCodex(h.projectDir())
	out := c.Abilities[:0]
	for _, a := range c.Abilities {
		if a.ID != id {
			out = append(out, a)
		}
	}
	c.Abilities = out
	_ = story.SaveCodex(h.projectDir(), c)
	h.writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) PostCodexBatchDelete(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	var req struct {
		Kind string   `json:"kind"` // glossary | power | ability
		IDs  []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.IDs) == 0 {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择要删除的条目"})
		return
	}
	del := make(map[string]bool, len(req.IDs))
	for _, id := range req.IDs {
		del[id] = true
	}
	c, err := story.LoadCodex(h.projectDir())
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	switch req.Kind {
	case "glossary":
		out := c.Glossary[:0]
		for _, g := range c.Glossary {
			if !del[g.ID] {
				out = append(out, g)
			}
		}
		c.Glossary = out
	case "power":
		out := c.PowerRanks[:0]
		for _, p := range c.PowerRanks {
			if !del[p.ID] {
				out = append(out, p)
			}
		}
		c.PowerRanks = out
	case "ability":
		out := c.Abilities[:0]
		for _, a := range c.Abilities {
			if !del[a.ID] {
				out = append(out, a)
			}
		}
		c.Abilities = out
	default:
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不支持的批量删除类型"})
		return
	}
	if err := story.SaveCodex(h.projectDir(), c); err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, c)
}
