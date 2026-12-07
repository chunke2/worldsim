package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"worldsim/internal/story"
)

func TestSceneCRUDAndBatchDelete(t *testing.T) {
	root := t.TempDir()
	writeProjectFile(t, root, "storys/demo/config.json", `{"language":"zh","project_format_version":3}`)
	writeProjectFile(t, root, "storys/demo/settings.json", `{"characters":[],"worldview":[],"organizations":[],"relations":[]}`)

	h := NewHandlers(nil, "", nil, root, "test")
	selReq := httptest.NewRequest(http.MethodPost, "/api/projects/select", bytes.NewBufferString(`{"name":"demo"}`))
	selRec := httptest.NewRecorder()
	h.PostProjectSelect(selRec, selReq)
	if selRec.Code != http.StatusOK {
		t.Fatalf("select project status = %d, body = %s", selRec.Code, selRec.Body.String())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/scenes", h.PostScene)
	mux.HandleFunc("PUT /api/scenes/{id}", h.PutScene)
	mux.HandleFunc("DELETE /api/scenes/{id}", h.DeleteScene)
	mux.HandleFunc("POST /api/settings/batch-delete", h.PostSettingsBatchDelete)

	// Empty name rejected
	reqBad := httptest.NewRequest(http.MethodPost, "/api/scenes", bytes.NewBufferString(`{"name":"  "}`))
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("empty name status = %d, want 400", recBad.Code)
	}

	// Create first scene
	req1 := httptest.NewRequest(http.MethodPost, "/api/scenes", bytes.NewBufferString(`{"name":"红砖招待所","tier":"一阶","tags":"204,207"}`))
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("POST /api/scenes status = %d, body = %s", rec1.Code, rec1.Body.String())
	}
	var created1 story.Scene
	if err := json.Unmarshal(rec1.Body.Bytes(), &created1); err != nil {
		t.Fatal(err)
	}
	if created1.ID != "s_1" || created1.Name != "红砖招待所" {
		t.Fatalf("unexpected created1: %+v", created1)
	}

	// Update scene (including clearing optional field)
	reqUpd := httptest.NewRequest(http.MethodPut, "/api/scenes/"+created1.ID, bytes.NewBufferString(`{"name":"红砖招待所（修订）","tier":"一阶 · 野生灰域","tags":""}`))
	recUpd := httptest.NewRecorder()
	mux.ServeHTTP(recUpd, reqUpd)
	if recUpd.Code != http.StatusOK {
		t.Fatalf("PUT /api/scenes status = %d, body = %s", recUpd.Code, recUpd.Body.String())
	}
	var updated story.Scene
	if err := json.Unmarshal(recUpd.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Name != "红砖招待所（修订）" || updated.Tier != "一阶 · 野生灰域" || updated.Tags != "" {
		t.Fatalf("unexpected updated scene: %+v", updated)
	}

	// Create second scene and delete first via DELETE
	req2 := httptest.NewRequest(http.MethodPost, "/api/scenes", bytes.NewBufferString(`{"name":"永延枢纽站","tier":"四阶"}`))
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /api/scenes #2 status = %d", rec2.Code)
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/api/scenes/s_1", nil)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/scenes/s_1 status = %d", recDel.Code)
	}

	// Batch delete s_2
	reqBatch := httptest.NewRequest(http.MethodPost, "/api/settings/batch-delete", bytes.NewBufferString(`{"kind":"scenes","ids":["s_2"]}`))
	recBatch := httptest.NewRecorder()
	mux.ServeHTTP(recBatch, reqBatch)
	if recBatch.Code != http.StatusOK {
		t.Fatalf("batch-delete scenes status = %d, body = %s", recBatch.Code, recBatch.Body.String())
	}
	var after story.ProjectSettings
	if err := json.Unmarshal(recBatch.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Scenes) != 0 {
		t.Fatalf("expected 0 scenes after delete+batch-delete, got %+v", after.Scenes)
	}
}
