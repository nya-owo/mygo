package text

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/internal/scene"
)

// Rasterizing a glyph takes a tenth of a millisecond and more, a third the
// first time DirectWrite makes its outline at a size: a page opening, with
// a few hundred glyphs to make at a size of its own, held its first frame
// for tens of milliseconds. So while a window paints, the glyphs its text
// lacks are noted and left blank, and once all is painted they are made at
// once, on as many cores as there are, and filled in. What is drawn is the
// same.

// asideGlyphs is an engine that rasterizes glyphs on other goroutines too.
type asideGlyphs interface {
	// glyphAside returns what rasterizes a glyph as glyph does, or
	// unhintedGlyph without hint, on any goroutine, with scratch, which it
	// may grow; nil where only the engine itself does, as for glyphs in
	// color.
	glyphAside(f *Font, id uint32, scale, dx float32, subpixel, hint bool) func(scratch *[]byte) bitmap
}

// laterGlyphs are the glyphs of the text painted since LaterGlyphs that are
// still to be rasterized.
type laterGlyphs struct {
	on    bool
	jobs  []laterGlyph
	shows []laterShow
}

type laterGlyph struct {
	key    glyphKey
	entry  *atlasEntry
	draw   func(scratch *[]byte) bitmap
	bitmap bitmap
}

// laterShow is a glyph of a scene that shows jobs[job], blank until then.
type laterShow struct {
	scene *scene.Scene
	glyph int32
	job   int32
}

// blank is the width of a glyph of a scene that is to show jobs[job].
func blank(job int32) float32 { return -1 - float32(job) }

// at notes that the glyph about to be i of into shows the glyph later is.
func (l *laterGlyphs) at(into *scene.Scene, i int, later int32) {
	l.shows = append(l.shows, laterShow{into, int32(i), later - 1})
}

// LaterGlyphs has AppendGlyphs leave the glyphs that are not rasterized yet
// blank until FinishGlyphs, which the painter calls before anything reads
// the scenes it painted.
func (s *System) LaterGlyphs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, s.later.on = s.engine().(asideGlyphs)
}

// FillGlyphs rasterizes the glyphs left blank so far and fills them in, for
// a painter that reads what it painted; those that follow are left blank
// again.
func (s *System) FillGlyphs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishGlyphs()
}

// FinishGlyphs rasterizes the glyphs left blank since LaterGlyphs and fills
// them in.
func (s *System) FinishGlyphs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishGlyphs()
	s.later.on = false
}

// glyphLater leaves the glyph of key for FinishGlyphs, and returns one more
// than its place in s.later.jobs: 0 when it is rasterized, or has to be now.
func (s *System) glyphLater(fe *glyphFastEntry, key glyphKey, scale float32, q, n int, hint bool) int32 {
	if !s.later.on {
		return 0
	}
	e, ok := s.glyphs[key]
	if !ok {
		if _, out := s.outGlyphs[key]; out {
			return 0
		}
		draw := s.engine().(asideGlyphs).glyphAside(key.font, key.id, scale, float32(q)/float32(n), key.subpixel, hint)
		if draw == nil {
			return 0
		}
		e = &atlasEntry{later: int32(len(s.later.jobs)) + 1}
		s.later.jobs = append(s.later.jobs, laterGlyph{key: key, entry: e, draw: draw})
		s.glyphs[key] = e
	}
	if e.later != 0 {
		fe.key, fe.entry = key, e
		e.used = s.frame
	}
	return e.later
}

// laterEach is how many glyphs a goroutine more is worth.
const laterEach = 4

func (s *System) finishGlyphs() {
	l := &s.later
	if len(l.jobs) == 0 {
		return
	}
	var next atomic.Int32
	work := func() {
		var scratch []byte
		for i := int(next.Add(1)) - 1; i < len(l.jobs); i = int(next.Add(1)) - 1 {
			j := &l.jobs[i]
			j.bitmap = j.draw(&scratch)
		}
	}
	var wg sync.WaitGroup
	for range min(len(l.jobs)/laterEach, runtime.GOMAXPROCS(0)-1, maxLaterHelp) {
		wg.Go(work)
	}
	work()
	wg.Wait()
	// Into the atlases in the order they were painted.
	for i := range l.jobs {
		j := &l.jobs[i]
		failed := s.failed
		j.entry.GlyphImage, j.entry.later = s.put(j.key.font, j.bitmap), 0
		if s.failed != failed { // left out of a full atlas
			delete(s.glyphs, j.key)
			if s.outGlyphs == nil {
				s.outGlyphs = map[glyphKey]struct{}{}
			}
			s.outGlyphs[j.key] = struct{}{}
		}
	}
	for _, sh := range l.shows {
		if int(sh.glyph) >= len(sh.scene.Glyphs) {
			continue // the scene painted anew since
		}
		g, gi := &sh.scene.Glyphs[sh.glyph], &l.jobs[sh.job].entry.GlyphImage
		if g.W != blank(sh.job) {
			continue
		}
		g.X, g.Y = g.X+gi.Left, g.Y+gi.Top
		g.W, g.H = float32(gi.W), float32(gi.H)
		g.U, g.V, g.UW, g.VH = gi.X, gi.Y, gi.W, gi.H
		g.Colored, g.Subpixel, g.Thin = gi.Colored, gi.Subpixel, gi.Thin
	}
	clear(l.jobs)
	clear(l.shows)
	l.jobs, l.shows = l.jobs[:0], l.shows[:0]
	// The fast table may hold those left out.
	if s.full[0] || s.full[1] {
		s.clearFastGlyphs()
	}
}

// maxLaterHelp bounds the goroutines that rasterize glyphs besides the main
// one: DirectWrite takes locks of its own, and more gain nothing.
const maxLaterHelp = 7
