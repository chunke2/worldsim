package story

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"worldsim/internal/attach"
	"worldsim/internal/fsutil"
)

type DocItem struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	Ext         string `json:"ext"`
	Extractable bool   `json:"extractable"`
	Pinned      bool   `json:"pinned"`
	UploadedAt  string `json:"uploaded_at"`
}

type docsMeta struct {
	Pinned map[string]bool `json:"pinned"`
}

func DocsDir(projectDir string) string {
	return filepath.Join(projectDir, "docs")
}

func docsMetaPath(projectDir string) string {
	return filepath.Join(DocsDir(projectDir), "_meta.json")
}

func sanitizeDocName(name string) (string, error) {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." || base == "_meta.json" || strings.ContainsAny(base, `/\`) {
		return "", fmt.Errorf("无效的文件名")
	}
	return base, nil
}

func loadDocsMeta(projectDir string) docsMeta {
	b, err := os.ReadFile(docsMetaPath(projectDir))
	if err != nil {
		return docsMeta{Pinned: map[string]bool{}}
	}
	var m docsMeta
	if json.Unmarshal(b, &m) != nil || m.Pinned == nil {
		return docsMeta{Pinned: map[string]bool{}}
	}
	return m
}

func saveDocsMeta(projectDir string, m docsMeta) error {
	if err := os.MkdirAll(DocsDir(projectDir), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(docsMetaPath(projectDir), b)
}

func ListDocs(projectDir string) ([]DocItem, error) {
	dir := DocsDir(projectDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []DocItem{}, nil
		}
		return nil, err
	}
	meta := loadDocsMeta(projectDir)
	var items []DocItem
	for _, e := range entries {
		if e.IsDir() || e.Name() == "_meta.json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		_, extractable := attach.ExtractText(e.Name(), data)
		items = append(items, DocItem{
			Name:        e.Name(),
			Size:        info.Size(),
			Ext:         strings.ToLower(filepath.Ext(e.Name())),
			Extractable: extractable,
			Pinned:      meta.Pinned[e.Name()],
			UploadedAt:  info.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Pinned != items[j].Pinned {
			return items[i].Pinned
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

func SaveDoc(projectDir, name string, data []byte) (*DocItem, error) {
	clean, err := sanitizeDocName(name)
	if err != nil {
		return nil, err
	}
	if len(data) > attach.MaxBytes {
		return nil, fmt.Errorf("文件超过 8MB 限制")
	}
	dir := DocsDir(projectDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(dir, clean), data); err != nil {
		return nil, err
	}
	_, extractable := attach.ExtractText(clean, data)
	meta := loadDocsMeta(projectDir)
	return &DocItem{
		Name:        clean,
		Size:        int64(len(data)),
		Ext:         strings.ToLower(filepath.Ext(clean)),
		Extractable: extractable,
		Pinned:      meta.Pinned[clean],
		UploadedAt:  time.Now().Format(time.RFC3339),
	}, nil
}

func ReadDocText(projectDir, name string) (string, bool, bool, error) {
	clean, err := sanitizeDocName(name)
	if err != nil {
		return "", false, false, err
	}
	data, err := os.ReadFile(filepath.Join(DocsDir(projectDir), clean))
	if err != nil {
		return "", false, false, err
	}
	text, ok := attach.ExtractText(clean, data)
	meta := loadDocsMeta(projectDir)
	return text, ok, meta.Pinned[clean], nil
}

func UpdateDoc(projectDir, name string, text *string, pinned *bool) error {
	clean, err := sanitizeDocName(name)
	if err != nil {
		return err
	}
	target := filepath.Join(DocsDir(projectDir), clean)
	if _, err := os.Stat(target); err != nil {
		return err
	}
	if text != nil {
		if err := fsutil.WriteFileAtomic(target, []byte(*text)); err != nil {
			return err
		}
	}
	if pinned != nil {
		meta := loadDocsMeta(projectDir)
		if *pinned {
			meta.Pinned[clean] = true
		} else {
			delete(meta.Pinned, clean)
		}
		if err := saveDocsMeta(projectDir, meta); err != nil {
			return err
		}
	}
	return nil
}

func DeleteDoc(projectDir, name string) error {
	clean, err := sanitizeDocName(name)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(DocsDir(projectDir), clean)); err != nil && !os.IsNotExist(err) {
		return err
	}
	meta := loadDocsMeta(projectDir)
	if meta.Pinned[clean] {
		delete(meta.Pinned, clean)
		_ = saveDocsMeta(projectDir, meta)
	}
	return nil
}

// truncateUTF8Bytes returns a valid UTF-8 prefix of s whose byte length is at most maxBytes.
func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	n := 0
	for n < len(s) {
		_, size := utf8.DecodeRuneInString(s[n:])
		if size <= 0 || n+size > maxBytes {
			break
		}
		n += size
	}
	return s[:n]
}

// isStyleAnchorDoc reports whether a document is a Few-Shot golden style anchor.
func isStyleAnchorDoc(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(lower, "style_anchor") || strings.Contains(name, "黄金样章")
}

// BuildStyleAnchorContext returns aggregated text of Few-Shot golden style anchor docs
// up to maxBytes so prose generation, revision, and polish imitate real human cadence.
func BuildStyleAnchorContext(projectDir string, maxBytes int) string {
	if projectDir == "" || maxBytes <= 0 {
		return ""
	}
	items, err := ListDocs(projectDir)
	if err != nil || len(items) == 0 {
		return ""
	}
	var b strings.Builder
	for _, it := range items {
		if !it.Extractable || !isStyleAnchorDoc(it.Name) {
			continue
		}
		text, ok, _, err := ReadDocText(projectDir, it.Name)
		if err != nil || !ok || strings.TrimSpace(text) == "" {
			continue
		}
		entry := fmt.Sprintf("【文风示范样本：%s】\n%s\n\n", it.Name, strings.TrimSpace(text))
		if b.Len()+len(entry) > maxBytes {
			remain := maxBytes - b.Len()
			if remain > 200 {
				b.WriteString(truncateUTF8Bytes(entry, remain))
			}
			break
		}
		b.WriteString(entry)
	}
	return strings.TrimSpace(b.String())
}

// BuildPinnedDocsContext returns aggregated text of pinned authoritative docs
// up to maxBytes for FactCheck/prompt reference.
func BuildPinnedDocsContext(projectDir string, maxBytes int) string {
	if projectDir == "" || maxBytes <= 0 {
		return ""
	}
	items, err := ListDocs(projectDir)
	if err != nil || len(items) == 0 {
		return ""
	}
	var b strings.Builder
	for _, it := range items {
		if !it.Pinned || !it.Extractable || isStyleAnchorDoc(it.Name) {
			continue
		}
		text, ok, _, err := ReadDocText(projectDir, it.Name)
		if err != nil || !ok || strings.TrimSpace(text) == "" {
			continue
		}
		entry := fmt.Sprintf("【权威文档：%s】\n%s\n\n", it.Name, strings.TrimSpace(text))
		if b.Len()+len(entry) > maxBytes {
			remain := maxBytes - b.Len()
			if remain > 200 {
				b.WriteString(truncateUTF8Bytes(entry, remain))
			}
			break
		}
		b.WriteString(entry)
	}
	return strings.TrimSpace(b.String())
}
