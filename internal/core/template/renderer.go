package template

import (
	"bytes"
	"fmt"
	htmltpl "html/template"
	"strings"
	texttpl "text/template"
	"time"

	"notifier/internal/domain"
)

// funcMap returns the shared template functions.
// For html/template we return a htmltpl.FuncMap (same underlying type).
func textFuncMap() texttpl.FuncMap {
	return texttpl.FuncMap{
		"formatDate":  formatDate,
		"formatPrice": formatPrice,
		"truncate":    truncate,
		"upper":       strings.ToUpper,
		"lower":       strings.ToLower,
	}
}

func htmlFuncMap() htmltpl.FuncMap {
	return htmltpl.FuncMap{
		"formatDate":  formatDate,
		"formatPrice": formatPrice,
		"truncate":    truncate,
		"upper":       strings.ToUpper,
		"lower":       strings.ToLower,
	}
}

func formatDate(t time.Time, layout string) string {
	return t.Format(layout)
}

func formatPrice(amount float64, currency string) string {
	return fmt.Sprintf("%.2f %s", amount, currency)
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// Renderer compiles and executes domain.Template templates.
type Renderer struct {
	cache cache
}

// NewRenderer creates a new Renderer.
func NewRenderer() *Renderer {
	return &Renderer{}
}

// Render executes the template with the provided data and returns the rendered
// subject, HTML body, and plain-text body.
func (r *Renderer) Render(tpl *domain.Template, data map[string]any) (subject, bodyHTML, bodyText string, err error) {
	key := cacheKey{ID: tpl.ID, Version: tpl.Version}

	compiled, ok := r.cache.get(key)
	if !ok {
		compiled, err = r.compile(tpl)
		if err != nil {
			return
		}
		r.cache.set(key, compiled)
	}

	subject, err = execute(compiled.subject, data)
	if err != nil {
		err = fmt.Errorf("template renderer: subject: %w", err)
		return
	}

	bodyText, err = executeText(compiled.bodyText, data)
	if err != nil {
		err = fmt.Errorf("template renderer: body_text: %w", err)
		return
	}

	bodyHTML, err = executeHTML(compiled.bodyHTML, data)
	if err != nil {
		err = fmt.Errorf("template renderer: body_html: %w", err)
		return
	}

	return
}

func (r *Renderer) compile(tpl *domain.Template) (*compiledTemplates, error) {
	subjectTpl, err := texttpl.New("subject").Funcs(textFuncMap()).Parse(tpl.Subject)
	if err != nil {
		return nil, fmt.Errorf("template renderer: compile subject: %w", err)
	}

	bodyTextTpl, err := texttpl.New("body_text").Funcs(textFuncMap()).Parse(tpl.BodyText)
	if err != nil {
		return nil, fmt.Errorf("template renderer: compile body_text: %w", err)
	}

	bodyHTMLTpl, err := htmltpl.New("body_html").Funcs(htmlFuncMap()).Parse(tpl.BodyHTML)
	if err != nil {
		return nil, fmt.Errorf("template renderer: compile body_html: %w", err)
	}

	return &compiledTemplates{
		subject:  subjectTpl,
		bodyText: bodyTextTpl,
		bodyHTML: bodyHTMLTpl,
	}, nil
}

func execute(tpl *texttpl.Template, data map[string]any) (string, error) {
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func executeText(tpl *texttpl.Template, data map[string]any) (string, error) {
	return execute(tpl, data)
}

func executeHTML(tpl *htmltpl.Template, data map[string]any) (string, error) {
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
