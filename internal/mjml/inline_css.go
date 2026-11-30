package mjml

import (
	"fmt"
	"strings"

	juicer "github.com/customerio/go-juicer"
)

// inlineCSS applies the CSS of the inline mj-style elements to the style
// attributes of the rendered document (mjml/render.rs with the css-inline
// feature; mjml does the same with juice).
//
// Only the inline CSS is applied: the <style> elements already in the
// document are neither read nor removed. Rules that cannot be inlined
// (@media and other at-rules, :hover and similar pseudo-classes, pseudo-
// elements) are kept in a <style> element added at the end of <head>.
// Declarations already in a style attribute win over inlined ones, except
// over a declaration marked !important, which keeps its !important. Rules a
// browser would reject are skipped. The document is re-serialized only
// when it has inline CSS; see docs/port/STATUS.md for what that changes.
func inlineCSS(html string, styles []string) (out string, err error) {
	css := strings.Join(styles, "\n")
	if strings.TrimSpace(css) == "" {
		return html, nil
	}
	defer func() {
		if r := recover(); r != nil {
			out, err = "", fmt.Errorf("inliner panic: %v", r)
		}
	}()
	in, err := juicer.New(
		juicer.ExtraCSS(css),
		juicer.ApplyStyleTags(false),
		juicer.RemoveStyleTags(false),
		juicer.InsertPreservedExtraCSS(true),
		juicer.PreserveImportant(true),
		juicer.PreservedSelectors(preservedPseudoElements...),
		// Change style attributes only: no width, height, bgcolor, align or
		// background attributes copied from the CSS.
		juicer.ApplyWidthAttributes(false),
		juicer.ApplyHeightAttributes(false),
		juicer.ApplyAttributesTableElements(false),
	)
	if err != nil {
		return "", err
	}
	out, err = in.Inline(html)
	if err != nil {
		return "", err
	}
	return out, nil
}

// preservedPseudoElements keeps pseudo-element rules in <style>: they style
// generated content, which a style attribute cannot reach. Matching is by
// substring, so "::" covers every CSS3 pseudo-element and the others cover
// the CSS2 single-colon forms.
var preservedPseudoElements = []string{"::", ":before", ":after", ":first-line", ":first-letter"}
