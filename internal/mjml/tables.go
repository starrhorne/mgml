package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseFn parses an element whose ElementStart token is tag.
type parseFn func(c *cursor, tag token) (Child, error)

// decodeFn decodes one JSON child.
type decodeFn func(v jsonx.Value) (Child, error)

// pf adapts a typed element parser to a parseFn. Returning nil explicitly on
// error keeps a typed nil pointer out of the Child interface.
func pf[T Child](f func(*cursor, token) (T, error)) parseFn {
	return func(c *cursor, tag token) (Child, error) {
		v, err := f(c, tag)
		if err != nil {
			return nil, err
		}
		return v, nil
	}
}

// df adapts a typed element decoder to a decodeFn (see pf).
func df[T Child](f func(jsonx.Value) (T, error)) decodeFn {
	return func(v jsonx.Value) (Child, error) {
		r, err := f(v)
		if err != nil {
			return nil, err
		}
		return r, nil
	}
}

// Dispatch tables. They are filled in init to avoid initialization cycles.
var (
	bodyParsers        map[string]parseFn // the 16 body components + mj-include
	includeBodyParsers map[string]parseFn // the 16 body components only
	headParsers        map[string]parseFn // mj-attributes mj-breakpoint mj-font mj-include mj-preview mj-raw mj-style mj-title
	includeHeadParsers map[string]parseFn // headParsers without mj-include

	bodyDecoders        map[string]decodeFn // comment, the 16 body components, mj-include
	includeBodyDecoders map[string]decodeFn // comment, the 16 body components
	rawDecoders         map[string]decodeFn // comment only
	headDecoders        map[string]decodeFn // comment, mj-attributes, mj-breakpoint, mj-font, mj-include, mj-preview, mj-raw, mj-style, mj-title
	includeHeadDecoders map[string]decodeFn // headDecoders without mj-include
)

func init() {
	includeBodyParsers = map[string]parseFn{
		TagMjAccordion: pf(parseMjAccordion),
		TagMjButton:    pf(parseMjButton),
		TagMjCarousel:  pf(parseMjCarousel),
		TagMjColumn:    pf(parseMjColumn),
		TagMjDivider:   pf(parseMjDivider),
		TagMjGroup:     pf(parseMjGroup),
		TagMjHero:      pf(parseMjHero),
		TagMjImage:     pf(parseMjImage),
		TagMjNavbar:    pf(parseMjNavbar),
		TagMjRaw:       pf(parseMjRaw),
		TagMjSection:   pf(parseMjSection),
		TagMjSocial:    pf(parseMjSocial),
		TagMjSpacer:    pf(parseMjSpacer),
		TagMjTable:     pf(parseMjTable),
		TagMjText:      pf(parseMjText),
		TagMjWrapper:   pf(parseMjWrapper),
	}
	bodyParsers = map[string]parseFn{TagMjInclude: parseIncludeBody}
	for k, v := range includeBodyParsers {
		bodyParsers[k] = v
	}
	includeHeadParsers = map[string]parseFn{
		TagMjAttributes: pf(parseMjAttributes),
		TagMjBreakpoint: pf(parseMjBreakpoint),
		TagMjFont:       pf(parseMjFont),
		TagMjPreview:    pf(parseMjPreview),
		TagMjRaw:        pf(parseMjRaw),
		TagMjStyle:      pf(parseMjStyle),
		TagMjTitle:      pf(parseMjTitle),
	}
	headParsers = map[string]parseFn{TagMjInclude: parseIncludeHead}
	for k, v := range includeHeadParsers {
		headParsers[k] = v
	}

	includeBodyDecoders = map[string]decodeFn{
		TagComment:     df(decodeComment),
		TagMjAccordion: df(decodeMjAccordion),
		TagMjButton:    df(decodeMjButton),
		TagMjCarousel:  df(decodeMjCarousel),
		TagMjColumn:    df(decodeMjColumn),
		TagMjDivider:   df(decodeMjDivider),
		TagMjGroup:     df(decodeMjGroup),
		TagMjHero:      df(decodeMjHero),
		TagMjImage:     df(decodeMjImage),
		TagMjNavbar:    df(decodeMjNavbar),
		TagMjRaw:       df(decodeMjRaw),
		TagMjSection:   df(decodeMjSection),
		TagMjSocial:    df(decodeMjSocial),
		TagMjSpacer:    df(decodeMjSpacer),
		TagMjTable:     df(decodeMjTable),
		TagMjText:      df(decodeMjText),
		TagMjWrapper:   df(decodeMjWrapper),
	}
	bodyDecoders = map[string]decodeFn{TagMjInclude: df(decodeIncludeBody)}
	for k, v := range includeBodyDecoders {
		bodyDecoders[k] = v
	}
	rawDecoders = map[string]decodeFn{TagComment: df(decodeComment)}
	includeHeadDecoders = map[string]decodeFn{
		TagComment:      df(decodeComment),
		TagMjAttributes: df(decodeMjAttributes),
		TagMjBreakpoint: df(decodeMjBreakpoint),
		TagMjFont:       df(decodeMjFont),
		TagMjPreview:    df(decodeMjPreview),
		TagMjRaw:        df(decodeMjRaw),
		TagMjStyle:      df(decodeMjStyle),
		TagMjTitle:      df(decodeMjTitle),
	}
	headDecoders = map[string]decodeFn{TagMjInclude: df(decodeIncludeHead)}
	for k, v := range includeHeadDecoders {
		headDecoders[k] = v
	}
}
