package engine

import "sync"

// singleflightGroup collapses concurrent identical fetches into one
// upstream request. It is a tiny equivalent of golang.org/x/sync/singleflight
// with a status code result, avoiding an extra dependency.
type singleflightGroup struct {
	mu sync.Mutex
	m  map[string]*call
}

type call struct {
	wg     sync.WaitGroup
	status int
	err    error
}

func newSingleflightGroup() *singleflightGroup {
	return &singleflightGroup{m: map[string]*call{}}
}

// Do executes fn for the given key. Concurrent callers of Do with the
// same key block until the first invocation finishes and share its
// result.
func (g *singleflightGroup) Do(key string, fn func() (int, error)) (int, error) {
	g.mu.Lock()
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.status, c.err
	}
	c := &call{}
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	c.status, c.err = fn()
	c.wg.Done()

	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
	return c.status, c.err
}
