package template

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"notifier/internal/domain"
)

func newTpl(subject, bodyHTML, bodyText string) *domain.Template {
	return &domain.Template{
		ID:       uuid.New(),
		Version:  1,
		Subject:  subject,
		BodyHTML: bodyHTML,
		BodyText: bodyText,
	}
}

func TestRender_VariableSubstitution(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl(
		"Hello, {{index . \"name\"}}!",
		"<b>Hello, {{index . \"name\"}}!</b>",
		"Hello, {{index . \"name\"}}!",
	)
	data := map[string]any{"name": "World"}

	subj, html, text, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "Hello, World!" {
		t.Errorf("subject: got %q, want %q", subj, "Hello, World!")
	}
	if html != "<b>Hello, World!</b>" {
		t.Errorf("bodyHTML: got %q, want %q", html, "<b>Hello, World!</b>")
	}
	if text != "Hello, World!" {
		t.Errorf("bodyText: got %q, want %q", text, "Hello, World!")
	}
}

func TestRender_FormatDate(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl(
		`{{formatDate (index . "ts") "2006-01-02"}}`,
		`{{formatDate (index . "ts") "2006-01-02"}}`,
		`{{formatDate (index . "ts") "2006-01-02"}}`,
	)
	ts := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)
	data := map[string]any{"ts": ts}

	subj, _, _, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "2024-03-15" {
		t.Errorf("formatDate: got %q, want %q", subj, "2024-03-15")
	}
}

func TestRender_FormatPrice(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl(
		`{{formatPrice (index . "amount") (index . "currency")}}`,
		`{{formatPrice (index . "amount") (index . "currency")}}`,
		`{{formatPrice (index . "amount") (index . "currency")}}`,
	)
	data := map[string]any{"amount": 99.9, "currency": "USD"}

	subj, _, _, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "99.90 USD" {
		t.Errorf("formatPrice: got %q, want %q", subj, "99.90 USD")
	}
}

func TestRender_CacheHit(t *testing.T) {
	r := NewRenderer()

	// Step 1: render a valid template (populates the cache).
	id := uuid.New()
	tpl1 := &domain.Template{
		ID:      id,
		Version: 1,
		Subject: "hi {{index . \"x\"}}",
	}
	data := map[string]any{"x": "world"}

	subj, _, _, err := r.Render(tpl1, data)
	if err != nil {
		t.Fatalf("first render: %v", err)
	}
	if subj != "hi world" {
		t.Errorf("first render subject: got %q, want %q", subj, "hi world")
	}

	// Step 2: build a second template with the SAME ID+Version but invalid syntax.
	// If the renderer re-compiles, this will fail.  If it uses the cache, it succeeds.
	tpl2 := &domain.Template{
		ID:      id,
		Version: 1,           // same version → same cache key
		Subject: "{{invalid", // deliberately broken
	}

	subj2, _, _, err := r.Render(tpl2, data)
	if err != nil {
		t.Fatalf("cache-hit render returned error (cache miss?): %v", err)
	}
	// Output must come from the cached (valid) template, not the broken one.
	if subj2 != "hi world" {
		t.Errorf("cache-hit subject: got %q, want %q", subj2, "hi world")
	}
}

func TestRender_TruncateFunction(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl(`{{truncate (index . "s") 5}}`, "", "")
	data := map[string]any{"s": "Hello, World!"}

	subj, _, _, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "Hello" {
		t.Errorf("truncate: got %q, want %q", subj, "Hello")
	}
}

func TestRender_UpperLower(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl(`{{upper (index . "s")}} {{lower (index . "s")}}`, "", "")
	data := map[string]any{"s": "Hello"}

	subj, _, _, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "HELLO hello"
	if subj != want {
		t.Errorf("upper/lower: got %q, want %q", subj, want)
	}
}

func TestRender_HTMLEscaping(t *testing.T) {
	r := NewRenderer()
	tpl := newTpl("", `<p>{{index . "val"}}</p>`, "")
	data := map[string]any{"val": "<script>alert(1)</script>"}

	_, html, _, err := r.Render(tpl, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// html/template should escape the script tag.
	if html == "<p><script>alert(1)</script></p>" {
		t.Errorf("HTML body not escaped: got %q", html)
	}
}
