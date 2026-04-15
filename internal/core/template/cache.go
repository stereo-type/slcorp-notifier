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
