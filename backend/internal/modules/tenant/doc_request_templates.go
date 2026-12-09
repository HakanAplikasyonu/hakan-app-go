package tenant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// settingDocRequestTemplates is the organizations.settings key holding the
// office's own document request templates (quick chips of the "Belge iste"
// form). Limits match a document request: title 200, note 1000 characters,
// due days 1..90.
const settingDocRequestTemplates = "doc_request_templates"

const (
	maxDocRequestTemplates = 30
	maxTemplateTitle       = 200
	maxTemplateNote        = 1000
	maxTemplateDueDays     = 90
)

type docRequestTemplate struct {
	Title   string `json:"title"`
	Note    string `json:"note"`
	DueDays *int   `json:"due_days"`
}

// validateDocRequestTemplates checks the templates in a settings patch, if
// the patch carries them. null removes the key and is accepted.
func validateDocRequestTemplates(patch []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(patch, &m); err != nil {
		return errors.New("settings must be a JSON object")
	}
	raw, ok := m[settingDocRequestTemplates]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var list []docRequestTemplate
	if err := dec.Decode(&list); err != nil {
		return errors.New("doc_request_templates must be a list of {title, note, due_days}")
	}
	if len(list) > maxDocRequestTemplates {
		return fmt.Errorf("doc_request_templates accepts at most %d templates", maxDocRequestTemplates)
	}
	for i, t := range list {
		title := strings.TrimSpace(t.Title)
		if title == "" || utf8.RuneCountInString(title) > maxTemplateTitle {
			return fmt.Errorf("doc_request_templates[%d].title must be 1-%d characters", i, maxTemplateTitle)
		}
		if utf8.RuneCountInString(t.Note) > maxTemplateNote {
			return fmt.Errorf("doc_request_templates[%d].note must be at most %d characters", i, maxTemplateNote)
		}
		if t.DueDays != nil && (*t.DueDays < 1 || *t.DueDays > maxTemplateDueDays) {
			return fmt.Errorf("doc_request_templates[%d].due_days must be between 1 and %d", i, maxTemplateDueDays)
		}
	}
	return nil
}
