package site

import (
	"github.com/yychi/quartz-go/internal/ofm"
)

// renderDocContent renders a note's markdown for the page at pageSlug. When the
// bases feature is enabled, ```base code blocks embedded in the note render as
// live base views; otherwise they stay ordinary code blocks.
func (s *Site) renderDocContent(doc *ofm.Doc, pageSlug string) ([]byte, error) {
	return s.renderDocContentInSession(doc, pageSlug, nil)
}

// renderDocContentInSession renders a document inside a page-scoped OFM
// RenderSession. A nil session keeps the standalone rendering behaviour (one
// transclusion sequence per call); Canvas pages pass one session for the whole
// page so every node shares the same id namespace.
func (s *Site) renderDocContentInSession(doc *ofm.Doc, pageSlug string, sess *ofm.RenderSession) ([]byte, error) {
	if !s.Cfg.Features.BasesOn() {
		if sess != nil {
			return s.Engine.RenderToBytesInSessionOnPage(sess, pageSlug, doc.Source, doc.AST)
		}
		return s.Engine.RenderToBytesOnPage(pageSlug, doc.Source, doc.AST)
	}
	hook := func(source string) string {
		return s.renderEmbeddedBase(pageSlug, source)
	}
	if sess != nil {
		return s.Engine.RenderToBytesWithBaseHookInSessionOnPage(sess, pageSlug, doc.Source, doc.AST, hook)
	}
	return s.Engine.RenderToBytesWithBaseHookOnPage(pageSlug, doc.Source, doc.AST, hook)
}
