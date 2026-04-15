package template

import (
	htmltpl "html/template"
	"sync"
	texttpl "text/template"

	"github.com/google/uuid"
)

type cacheKey struct {
	ID      uuid.UUID
	Version int
}

type compiledTemplates struct {
	subject  *texttpl.Template
	bodyText *texttpl.Template
	bodyHTML *htmltpl.Template
}

type cache struct {
	m sync.Map
}

func (c *cache) get(key cacheKey) (*compiledTemplates, bool) {
	v, ok := c.m.Load(key)
	if !ok {
		return nil, false
	}
	return v.(*compiledTemplates), true
}

func (c *cache) set(key cacheKey, tpls *compiledTemplates) {
	c.m.Store(key, tpls)
}

// getOrStore returns a cached compiled template for key, or calls compile to
// produce one.  Under concurrent load only one compilation may lose the race;
// the winner's value is always returned, avoiding duplicate work leaking into
// callers.
func (c *cache) getOrStore(key cacheKey, compile func() (*compiledTemplates, error)) (*compiledTemplates, error) {
	if v, ok := c.m.Load(key); ok {
		return v.(*compiledTemplates), nil
	}
	compiled, err := compile()
	if err != nil {
		return nil, err
	}
	actual, _ := c.m.LoadOrStore(key, compiled)
	return actual.(*compiledTemplates), nil
}
