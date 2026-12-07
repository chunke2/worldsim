package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"worldsim/internal/attach"
	"worldsim/internal/config"
	"worldsim/internal/story"
)

func (h *Handlers) GetDocs(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	items, err := story.ListDocs(h.projectDir())
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *Handlers) PostDocs(w http.ResponseWriter, r *http.Request) {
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
	var saved []*story.DocItem
	for _, header := range files {
		f, err := header.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, attach.MaxBytes+1))
		f.Close()
		if err != nil {
			continue
		}
		item, err := story.SaveDoc(h.projectDir(), header.Filename, data)
		if err != nil {
			h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": header.Filename + ": " + err.Error()})
			return
		}
		saved = append(saved, item)
	}
	items, _ := story.ListDocs(h.projectDir())
	h.writeJSON(w, http.StatusOK, map[string]any{
		"saved": saved,
		"docs":  items,
	})
}

func (h *Handlers) GetDoc(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	name := r.PathValue("name")
	text, extractable, pinned, err := story.ReadDocText(h.projectDir(), name)
	if err != nil {
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "文档不存在"})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{
		"name":        name,
		"text":        text,
		"extractable": extractable,
		"pinned":      pinned,
	})
}

func (h *Handlers) PutDoc(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	name := r.PathValue("name")
	var req struct {
		Text   *string `json:"text,omitempty"`
		Pinned *bool   `json:"pinned,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	if err := story.UpdateDoc(h.projectDir(), name, req.Text, req.Pinned); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	items, _ := story.ListDocs(h.projectDir())
	h.writeJSON(w, http.StatusOK, map[string]any{"docs": items})
}

func (h *Handlers) DeleteDoc(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	name := r.PathValue("name")
	if err := story.DeleteDoc(h.projectDir(), name); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	items, _ := story.ListDocs(h.projectDir())
	h.writeJSON(w, http.StatusOK, map[string]any{"docs": items})
}

func (h *Handlers) PostDocApply(w http.ResponseWriter, r *http.Request) {
	if !h.ensureProject(w, r) {
		return
	}
	name := r.PathValue("name")
	var req struct {
		Action string `json:"action"` // settings_all | settings_rules | outline_replace | outline_append
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	text, ok, _, err := story.ReadDocText(h.projectDir(), name)
	if err != nil || !ok {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法读取文档文本内容"})
		return
	}

	switch req.Action {
	case "settings_all", "settings_rules":
		scope := "all"
		if req.Action == "settings_rules" {
			scope = "rules"
		}
		res, err := story.ParseSettingsFileAction(r.Context(), h.apiCfg, h.cfg, h.settings, text, scope)
		if err != nil {
			h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := story.SaveProjectSettings(h.settingsPath, h.settings); err != nil {
			h.writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if res.UpdatedSynopsis {
			_ = config.SaveConfig(h.cfgPath, h.cfg)
		}
		h.writeJSON(w, http.StatusOK, map[string]any{"result": res, "settings": h.settings, "config": h.cfg})

	case "outline_replace", "outline_append":
		if h.rejectIfTaskRunning(w, r) {
			return
		}
		mode := "replace"
		if req.Action == "outline_append" {
			mode = "append"
		} else {
			for _, ch := range h.state.Chapters {
				if ch.Status == story.StatusAccepted {
					h.writeJSON(w, http.StatusConflict, map[string]string{"error": "已有已确认章节，不能直接覆盖大纲；请选择「追加到末尾」"})
					return
				}
			}
		}
		res, err := story.ParseOutlineFileAction(r.Context(), h.apiCfg, h.cfg, h.state, h.progressPath, text, mode)
		if err != nil {
			h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.writeJSON(w, http.StatusOK, map[string]any{
			"parsed_arcs":     res.ParsedArcs,
			"parsed_chapters": res.ParsedChapters,
			"parsed_count":    res.ParsedChapters,
			"progress":        story.ProgressView(h.state),
		})

	default:
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不支持的操作类型"})
	}
}
