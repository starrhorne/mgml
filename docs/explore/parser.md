# mrml parser side: exact map for the Go port

Scope: the htmlparser tokenizer, the mrml prelude parser (cursor, tokens, warnings,
errors, limits, includes, loaders), the root/mjml entry, and a brief per-element
table. Sources:

- mrml (patched): `/home/user/mgml/tools/goldengen/vendor/mrml/packages/mrml-core/src`
  (all Rust paths below are relative to that `src`, unless prefixed `htmlparser/`).
- htmlparser 0.2.1: `/root/.cargo/registry/src/index.crates.io-1949cf8c6b5b557f/htmlparser-0.2.1/src`
  (abbreviated `htmlparser/lib.rs`, `htmlparser/stream.rs`, `htmlparser/xmlchar.rs`).
- Contract: `/home/user/mgml/api.go` and `/home/user/mgml/acceptance/README.md`.

Only the sync path is described. The async path (`Async*` traits, `async_parse*`) is
a line-for-line copy; the README says it is not tested.

All offsets are **byte offsets** into the text being tokenized (Go: index into the
Go string, which is UTF-8, so offsets carry over unchanged).

---------------------------------------------------------------------------

## 0. Architecture in one page

```
input string
  -> htmlparser::Tokenizer           (state machine; yields Token or Error)
  -> MrmlCursor::read_next_token     (patched: VoidCloseTracker + whitespace filter + MrmlToken::parse)
  -> MrmlCursor::next_token / rewind (one-token pushback stack `buffer`)
  -> element-specific parse functions (Component generic, body, raw, head, mjml, include, ...)
  -> Error (with origin + Span) / warnings Vec<Warning{kind,origin,span}>
```

Included files are parsed by a **child cursor** over a *wrapped copy* of the file
(`<mrml-fragment>` + content + `</mrml-fragment>`, or `<mjml>` + content +
`</mjml>` for an include directly under `<mjml>`). The child tokenizes the
wrapped string, so its raw spans are wrapper-relative; they are corrected by the
wrapper length exactly once (B2 patch, see section 7).

Everything is lazy: the tokenizer produces one token per `next_token` call, so a
tokenizer error (or text after the root) is only seen when the parser actually
pulls that token. This matters for includes (anything after the wrapper close
tag is never tokenized) and for the root (the root loop pulls tokens until the
stream ends, so trailing garbage is always seen).

---------------------------------------------------------------------------

## 1. htmlparser tokenizer

### 1.1 Token types and the spans they carry

`htmlparser/lib.rs:99-` (`enum Token`). All spans are `StrSpan{start,end}` with
**absolute** offsets into the original text (including BOM bytes, see 1.9).

| Token | Fields | `span` covers | Produced by |
|---|---|---|---|
| `ElementStart{prefix,local,span}` | | `<` through the end of the qname (`<mj-text`, `<o:p`). `local` = part after the colon (or whole name); `prefix` = part before (empty StrSpan if none). `prefix`/`local` spans are the name parts only (no `<`). | `parse_element_start_impl` (lib.rs:1088) |
| `Attribute{prefix,local,value,span}` | `value: Option<StrSpan>` | from the first char of the qname through the closing quote inclusive (`color = "red"` including spaces around `=`); for a valueless attribute the span is the name only. `value` span = text strictly between the quotes (may be empty). | `parse_attribute` (lib.rs:1124) |
| `ElementEnd{end:Open,span}` | | the single `>` byte | `parse_attribute` |
| `ElementEnd{end:Empty,span}` | | the two bytes `/>` (no whitespace allowed between) | `parse_attribute` |
| `ElementEnd{end:Close(prefix,local),span}` | | `</` through `>` inclusive, including any spaces before `>` (`</mj-text  >`) | `parse_close_element_impl` (lib.rs:1106) |
| `Text{text}` | | the text itself (`Token::span()` for Text is `text`). Runs until the next `<` byte, so it includes whitespace-only runs. | `parse_text_impl` (lib.rs:1192) |
| `Comment{text,span}` | `text` = between `<!--` and `-->` | whole `<!-- ... -->` | `parse_comment_impl` (lib.rs:861) |
| `ConditionalCommentStart{condition,span}` | | only the opening marker, see 1.4 | `parse_conditional_comment_impl` (lib.rs:799) |
| `ConditionalCommentEnd{span}` | | only the closing marker | same |
| `Declaration`, `ProcessingInstruction`, `DtdStart`, `EmptyDtd`, `EntityDeclaration`, `DtdEnd`, `Cdata` | | whole construct | see 1.6; mrml turns every one of them into `UnexpectedToken` |

mrml `Span` (`prelude/parser/token.rs:7`) = `{start,end}` of one of these spans;
`From<Token>` for `Span` (token.rs:37) uses `span` for all, `text` for `Text`.

Important derived spans mrml hands to parse functions:

- `tag: StrSpan` passed to every `parse(cursor, tag)` is `ElementStart.local`: the
  **local name only** (no `<`, no prefix). `tag.into()` = span of the name.
- `ElementStart.span` (`inner.span`) includes the `<` (and prefix).
- Which of the two an error/warning uses differs per site: see the span table in section 11.

### 1.2 Tokenizer state machine

`Tokenizer{stream, state, depth, fragment_parsing}`; states
`Declaration, AfterDeclaration, Dtd, AfterDtd, Elements, Attributes, AfterElements, End`
(lib.rs:`enum State`, `parse_next_impl` lib.rs:481-686).

Construction `Tokenizer::from(&str)` (lib.rs:425): if the text starts with bytes
`EF BB BF`, advance 3 (BOM skipped; positions are NOT rebased, see 1.9). State
starts at `Declaration`, depth 0, `fragment_parsing=false`.

Iterator driver (lib.rs:1214):

```
next():
  t = None
  while !stream.at_end() && state != End && t.is_none():
      t = parse_next_impl()          // may return None after consuming whitespace / state change
  if t is Err: stream.jump_to_end(); state = End
  return t
```

So: end of input returns `None` (iterator ends) regardless of state, including in
the middle of a tag or with unclosed elements. mrml converts `None` into
`EndOfStream` (kind `unexpected-eof`) in its `assert_*`/`assert_next` helpers.
After any tokenizer error the stream is jumped to end (subsequent `next` = None).

`parse_next_impl`: first `if at_end -> None`. Then by state:

1. `Declaration` (lib.rs:491): set state `AfterDeclaration`. If text at pos starts
   with the 6 bytes `<?xml ` (note the trailing space) -> `parse_declaration`
   (token `Declaration` or error). Else return None (loop continues).
2. `AfterDeclaration` (lib.rs:499), in this priority order:
   - starts with `<!DOCTYPE` or `<!doctype` -> `parse_doctype` (`EmptyDtd` -> state AfterDtd, `DtdStart` -> state Dtd; error otherwise)
   - `is_conditional_comment` (1.4) -> conditional comment token
   - `<!--` -> comment
   - `<?` -> if `<?xml ` : error `UnknownToken`; else processing instruction token
   - starts with xml space (` \t\n\r`) -> skip all spaces, return None
   - else state := `AfterDtd`, return None.
3. `Dtd` (lib.rs:527): only reachable after a `DtdStart`, which mrml rejects
   immediately, so unreachable in practice.
4. `AfterDtd` (lib.rs:576): conditional comment | comment | `<?` (as above) |
   `<!` anything else -> `UnknownToken` error | `<` -> state `Attributes`,
   `parse_element_start` | space -> skip | anything else (text) -> `UnknownToken`.
   Note: `</x>` here fails inside `parse_element_start` (qname cannot start with `/`) -> `InvalidElement`.
5. `Elements` (lib.rs:599), keyed on the current byte:
   - `<` followed (by `next_byte`; if `<` is the very last byte -> `UnknownToken`) by:
     - `!`: conditional comment | `<!--` comment | `<![CDATA[` cdata | else `UnknownToken`
     - `?`: not `<?xml ` -> PI; else `UnknownToken`
     - `/`: **depth bookkeeping first**: `if depth > 0 { depth -= 1 }`; then
       `if depth == 0 && !fragment_parsing { state = AfterElements } else { state = Elements }`;
       then `parse_close_element`. (The depth change happens even if the close tag then fails to parse.)
     - any other byte: state := `Attributes`; `parse_element_start`.
   - any other byte: `parse_text`.
6. `Attributes` (lib.rs:644): `parse_attribute`; on an `ElementEnd` result:
   `Open -> depth += 1`; then `if depth == 0 && !fragment_parsing { AfterElements } else { Elements }`.
   Note `Empty` does not change depth, so an empty root `<mjml/>` goes straight to
   `AfterElements`. Errors from here are `InvalidAttribute`.
7. `AfterElements` (lib.rs:661): conditional comment | `<!--` comment | `<?` PI
   (`<?xml ` -> UnknownToken) | space -> skip | everything else -> `UnknownToken`.
   So after the root closes only comments, conditional-comment markers, PIs and
   whitespace may follow. Text, another element start, another close tag, CDATA
   all yield a tokenizer error (mrml kind `syntax`).

Depth is **purely numeric** (count of `Open` ends minus count of any close tags,
floored at 0): close-tag names are never compared (this is D28). Void elements
are not special in the tokenizer: `<br>` increments depth like any element.
Consequence (stock behaviour, kept): an unclosed `<br>` anywhere (very common in
mj-text) leaves tokenizer depth one too high at `</mjml>`, so the tokenizer never
reaches `AfterElements`; trailing text/second roots are then not tokenizer errors
(they surface as mrml `UnexpectedToken` from the Root loop instead of `syntax`).
A Go tokenizer that copies the counter gets this for free.

### 1.3 Attributes in detail (`parse_attribute`, lib.rs:1124-1188)

```
attr_start = pos
has_space = at xml-space
skip spaces
if not at end:
    '/'  -> advance; require '>' (else error InvalidChar -> syntax); return ElementEnd Empty, span = "/>"
    '>'  -> advance; return ElementEnd Open, span = ">"
if !has_space:                       // checked AFTER the / and > checks
    if !at_end: error InvalidSpace   // e.g. <a b="1"c="2">  or  <a"
    else:       error UnexpectedEndOfStream
(prefix, local) = consume_qname()    // error InvalidName if empty / bad start
if try_consume_eq():                 // skips spaces, '=', spaces; if no '=' nothing consumed
    quote = consume_quote()          // must be ' or "; else error InvalidQuote (unquoted values are errors)
    value = consume_chars(c != quote)   // any chars incl '<', '>', newlines; entities NOT decoded
    consume_byte(quote)              // missing closing quote -> error
    Some(value)
else None                            // valueless attribute, e.g. `disabled`
span = slice_back(start)             // from qname start to current pos
```

Corner cases (all verified against the code):

- `<mjml ` followed immediately by EOF (trailing space): has_space, then
  `consume_qname` at end -> empty local -> `InvalidName` -> error (`syntax`), not EOF.
  But `<mjml` + EOF or `<mjml a` + EOF returns `None` from the iterator -> mrml `EndOfStream`.
  `<mjml a=` + EOF -> `consume_quote` fails (`UnexpectedEndOfStream`) -> `syntax`.
  `<mjml a="x` + EOF -> `syntax`.
- Valueless attribute with trailing spaces: `try_consume_eq` works on a copy, so the span
  stops at the name; spaces are consumed by the next call (`has_space` true).
- Attribute names use `consume_qname` (prefix allowed, `xml:lang`); mrml's generic map uses the qualified name `prefix:local`.
- Values: single or double quotes; the other quote kind is literal inside. No escape processing.
  Every char must satisfy `is_xml_char` (1.5) else `NonXmlChar` error.
- Whitespace around `=` is allowed (`a = "b"`); whitespace is `' ' \t \n \r` only.
- No whitespace requirement before `/>` or `>` (`<a b="1"/>` fine), but one is required between attributes.

### 1.4 Comments, conditional comments, text

**Comment** `<!--` ... `-->` (lib.rs:861):
`text` = chars from after `<!--` up to the first `-->`  (predicate: stop at a `-` that starts `-->`).
Errors (all -> `syntax`): missing `-->` (EOF), `text` contains `--`, `text` ends with `-`
(so `<!-- a --->` fails), a non-XML char. Note `<!---->` is valid (empty text); `<!--->` consumes to EOF -> error.

**Conditional comments** (`is_conditional_comment`, lib.rs:450). A construct is a
conditional comment (checked BEFORE plain comment in every state) if the input at
pos starts with any of: `<!--[if`, `<![if`, `<![endif`, `<!--<![endif`.
So `<!--[endif]-->` is an ordinary comment (text `[endif]`), while `<!--<![endif]-->`
and `<![endif]-->` are conditional-end markers.

Parsing (lib.rs:799-859):

```
if   starts "<!--[if"     : advance 5; condition = chars until first ']'  (text after "<!--[")
elif starts "<![if"       : advance 3; condition = chars until first ']'
elif starts "<![endif]"   : advance 3; consume chars until first ']' ; condition = None
elif starts "<!--<![endif": advance 7; consume chars until first ']' ; condition = None
else panic("oops")        // only reachable for "<![endif" not followed by "]"
advance 1                 // the ']'
if   starts ">-->"   : advance 4
elif starts "><!-->" : advance 6
elif starts "-->"    : advance 3
elif starts ">"      : advance 1
else panic("oops")
span = from token start to here
-> ConditionalCommentStart{condition,span} if condition else ConditionalCommentEnd{span}
```

Examples (spans verified by corpus): `<!--[if mso]>` is a Start token spanning exactly
those 13 bytes (corpus case `errors/unexpected-token-conditional-comment-in-body` reports `[23,36]`);
`<!--[if !mso]><!-->` is one Start token (the `<!-->` is swallowed); `<![endif]-->`
and `<!--<![endif]-->` and `<![endif]>` are End tokens. The HTML between a Start and
End marker is tokenized as ordinary content (elements/text), it is NOT hidden.
mrml discards `condition` (`ConditionalCommentStart{span}` only); conditional comment
AST content is the span text (`start.span.as_str()`, the full marker incl. `<!--[if mso]>`).

Panics: the two `panic!("oops")` plus an unterminated `]` (EOF: `advance(1)` goes
past `end`, the next slice `[pos..end]` panics) are **panics, not errors** in Rust
(goldengen wraps parse in `catch_unwind`; no corpus case can contain them).
Port rule: return a `syntax` error for malformed/unterminated conditional comments.
Corpus case `errors/syntax-malformed-conditional-comment` (`<mj-raw><!- -[if mso]>-->`)
is only an ordinary `<!` + `-` + space unknown token -> `syntax` (UnknownToken), no panic.

**Text** (`parse_text_impl`, lib.rs:1192): `text` = chars until the next `<` (must satisfy `is_xml_char`).
Additional rule: let `p` = byte index of the FIRST `>` in the text; if
`text[p.saturating_sub(2)..]` starts with `]]>` -> `InvalidCharacterData` (`syntax`).
(Quirk: slicing at a non-char-boundary panics in Rust when the first `>` is preceded by
multi-byte chars such as `日>`; a Go port should simply not implement a panic: apply the
`]]>`-before-first-`>` rule only, using a byte compare.) Bare `&`, `>` and entities are fine in text.
Text is only produced in state `Elements`; in the top-level states non-space content is an error.

### 1.5 Characters, names, whitespace

- XML space (`is_xml_space`, xmlchar.rs:120): exactly `0x20 0x09 0x0A 0x0D`. Used by tokenizer skipping and attribute separation.
- `is_xml_char` (xmlchar.rs:71): a char is allowed iff it is `>= 0x20`, or one of `\t \n \r`, and not U+FFFE / U+FFFF. So control chars (NUL, 0x01-0x08, 0x0B, 0x0C, 0x0E-0x1F) in text, comments, attribute values, PI/CDATA content are a `syntax` error (`NonXmlChar`); DEL (0x7F) and U+FEFF are allowed. Not checked in tag/attribute names (those fail on name rules anyway).
- Name chars (ASCII): `A-Z a-z 0-9 : _ - .`. Name-start (ASCII): `A-Z a-z : _` (ASCII branch accepts `<= 128` but only those are true). Non-ASCII ranges (hex): name-start = `C0-D6, D8-F6, F8-2FF, 370-37D, 37F-1FFF, 200C-200D, 2070-218F, 2C00-2FEF, 3001-D7FF, F900-FDCF, FDF0-FFFD, 10000-EFFFF`; name char = those plus `B7, 300-36F, 203F-2040`.
- `consume_qname` (stream.rs:473): scan name chars; the first `:` splits prefix/local, a second `:` -> `InvalidName`. Prefix (if non-empty) must start with a name-start char; local must be non-empty and start with a name-start char (so `a:`, `a:1`, `<1a>`, `< a>`, `<-a>` all fail). `:foo` yields prefix "" and local `foo` with the span including the colon. Uppercase is fine (names are case-sensitive; `MJ-TEXT` is just a name).
- Entities: none. `&amp;` etc stay verbatim in text and attribute values (README D18).
- The tokenizer never lowercases anything.

### 1.6 Everything that is a tokenizer-level error (kind `syntax`, no span)

All are `htmlparser::Error` wrapped as mrml `ParserError{origin, source}`; the
contract maps them to `syntax`, no span (position data inside htmlparser errors is a row/col, not exposed).

- Text (non-space) before the root element or after the root ended (`UnknownToken`).
- A second root element after the root ended; any close tag after the root ended.
- `<` followed by a space/digit/`/`/other non-name char as element start (`< mjml>`), `<` as final byte.
- `<!` + anything other than a comment / conditional comment / `<![CDATA[` (and, before the root, DOCTYPE).
- Comments: unterminated, containing `--`, ending in `-`.
- Close tags: `</` + qname + optional spaces + `>` required; `</a b>` is an error.
- Attribute problems (1.3): missing space between attributes, unquoted value, mismatched/unterminated quote, bad `/>`.
- Non-XML control chars or U+FFFE/FFFF in text/values/comments.
- `]]>` in text (rule in 1.4).
- Malformed XML declaration `<?xml ` ..., malformed DOCTYPE, malformed PI (target must be a name).
- Malformed/unterminated conditional comments (panic in Rust, see 1.4).

Tokens that are *valid* for the tokenizer but rejected by mrml (kind `unexpected-token`, WITH span, see `MrmlToken::parse`
token.rs:122): `Declaration` (`<?xml ... ?>`, span = whole declaration, corpus `[0,38]`), `ProcessingInstruction`
(`<?php echo 1; ?>`, corpus `[31,47]`), `EmptyDtd`/`DtdStart` (`<!DOCTYPE html>`, corpus `[0,15]`), `Cdata`
(corpus `[71,88]`, whole `<![CDATA[...]]>`), `EntityDeclaration`, `DtdEnd`. They can only be reached in the
states where the tokenizer emits them: Declaration/DOCTYPE only before the root; PI anywhere comments are allowed (including after the root and inside content, e.g. inside `mj-raw`); CDATA only in `Elements` state.
A minimal Go tokenizer may implement these tokens in simplified form as long as: (a) well-formed ones produce `unexpected-token` with the right span, (b) malformed ones produce `syntax`.
Grammar needed for exactness:
- Declaration: `<?xml` + S + `version` Eq quote `1.` digits* quote; optional S `encoding` Eq quote `[A-Za-z0-9._-]*` quote; optional `standalone` Eq quote (`yes`|`no`) quote; spaces; `?>`. Between parts exactly the checks in lib.rs:688-790 (`consume_spaces` after version and encoding).
- PI: `<?` + name + spaces* + chars up to first `?>` ; needs `?>`.
- DOCTYPE: `<!DOCTYPE` or `<!doctype` + S+ + name + S* + optional (`SYSTEM` S+ quoted | `PUBLIC` S+ quoted S+ quoted) + S* + (`[` -> DtdStart | `>` -> EmptyDtd), span through that `[`/`>`.
- CDATA: `<![CDATA[` ... first `]]>`.

### 1.7 B4 patch: stray void end tags (token.rs:216-341)

Patched `MrmlCursor` holds `source: &str`, `void_close: VoidCloseTracker`
(prelude/parser/mod.rs:231-270, token.rs:229). Every raw token from the tokenizer
goes through `track_token` BEFORE conversion to `MrmlToken`:

State: `depth, open_voids, last_start_void, fragment, after_root` (all zero/false initially; per cursor, i.e. fresh in each include child).

```
read_next_token():
  token = tokenizer.next()?  (Err -> ParserError{origin: cursor.origin, source})
  match track_token(token):
    Keep -> continue
    Skip -> return read_next_token()      // recursion: take the next token
    Err(e) -> return Err(e)
  mt = MrmlToken::parse(token)?            // maps htmlparser tokens, rejects the others (UnexpectedToken)
  if mt is Text && text.starts_with('\n' or '\r') && text.trim() is empty  -> return read_next_token()   // skipped
  return mt
```

`track_token`:

```
if after_root:                                   // only ever true after a stray void close happened
    Comment | ConditionalCommentStart | ConditionalCommentEnd | ProcessingInstruction -> Keep
    Text where every byte is ' ' '\t' '\n' '\r'  -> Skip
    anything else -> Err(ParserError{origin, source: UnknownToken})      // -> kind syntax
match token:
  ElementStart{local}            : last_start_void = is_void(local)
  ElementEnd Open                : depth += 1; if last_start_void { open_voids += 1 }
  ElementEnd Close(_, local):
      if is_void(local) && open_voids == 0:         // STRAY void end tag
          if !fragment:
              fragment = true
              tokenizer = Tokenizer::from_fragment(source, span.end .. source.len())   // new tokenizer: state=Elements, depth=0, fragment_parsing=true
          // depth NOT decremented (the stray close is ignored for tracking)
      else:
          if is_void(local): open_voids -= 1
          depth = depth.saturating_sub(1)
          if fragment && depth == 0: after_root = true
  (everything else, including ElementEnd Empty): nothing
Keep
```

`is_void` = `prelude/mod.rs:65` `is_void_element(local)`: `area base br col embed hr img input link meta param source track wbr` (lowercase, exact, prefix ignored).

Meaning: the tracker mirrors htmlparser's depth; when a void end tag arrives with no
open void start tag (`<br>` closed with `>` rather than `/>` and not yet matched by a
void end tag), the tokenizer is **replaced** by a fragment-mode tokenizer that starts
right after the stray tag and never moves to `AfterElements`; the tracker alone then decides
when the root has closed (`depth` hits 0) and rejects what htmlparser would reject after
the root (the whitelist above; note it differs slightly from stock: in `after_root`
mode text/whitespace is handled by the tracker, and a stray end tag after the root is
`syntax`). The fragment tokenizer can still emit non-conditional `<!`/CDATA/PI/etc. tokens by the usual rules.

How the *parsers* then treat the `ElementClose` token of a void name (body and
raw contexts): see sections 5.5 and 5.6. In all other contexts a void `ElementClose` is just a close tag.

Go advice: keep one `depth`/`openVoids`/`lastStartVoid`/`fragment`/`afterRoot` per cursor; implement the tokenizer with a `fragment bool`
and `restart(pos)` that sets `state=Elements, depth=0, fragment=true`. Without any stray void close the behaviour is exactly the stock tokenizer (the tracker only observes).

### 1.8 What the tokenizer does NOT do

No entity decoding, no case folding, no void-element awareness (except the B4 tracker),
no name matching between start and end tags, no duplicate-attribute detection, no
mandatory root-element check (an input with no element at all just yields no tokens),
no CDATA/PI/doctype acceptance beyond tokenizing them.

### 1.9 BOM and offsets

`Tokenizer::from` skips a leading `EF BB BF`, but `Stream.pos` starts at 3 and spans are
absolute, so **every span in a BOM file is 3 greater than the offset in the BOM-less text**
(and a `<mjml>` after a BOM has start 3). `Tokenizer::from_fragment` (B4 restart) has no BOM logic (pos given).
Included files are wrapped (`<mrml-fragment>` first), so a BOM at the start of an included file is not at
the start of the tokenized string: it is the character U+FEFF inside the wrapper's text content
(for a head/mjml include `Text("\u{feff}...")`: in `<mjml>`-level include children that is a non-blank text ->
`UnexpectedToken`; in head includes a `Text` child; in body includes a text child). U+FEFF is not Unicode
White_Space, so Rust `trim()` does not strip it.

---------------------------------------------------------------------------

## 2. mrml prelude parser: cursor, tokens

### 2.1 MrmlToken (token.rs:58-144)

`MrmlToken` = `Attribute`, `ConditionalCommentEnd`, `ConditionalCommentStart`, `Comment`, `ElementClose`, `ElementEnd{span,empty}`, `ElementStart`, `Text`.
`MrmlToken::parse` (token.rs:71): `Attribute/Comment/ElementEnd(Open|Empty|Close)/ElementStart/Cond*/Text` map 1:1; **every other token** (Declaration, PI, Dtd*, Entity, Cdata) -> `Error::UnexpectedToken{origin: cursor.origin(), position: that token's span}`.
`ElementClose{prefix,local,span}`: local = close tag name, prefix ignored by all parsers. `ElementEnd.empty` true for `/>`.
`MrmlToken::span()` = the token span (Text: the text span).
`Attribute::qualified_name()` = `local` or `prefix:local`; `ElementStart::qualified_name()` same.

### 2.2 MrmlCursor API (token.rs:343-435, mod.rs:231-349)

Fields: `tokenizer, source, void_close, buffer: Vec<MrmlToken>, origin, warnings: Vec<Warning>, source_offset, nested_error, element_depth, include_depth`.

- `MrmlCursor::new(source)`: origin `Root`, offsets 0, depths 0.
- `next_token()`: pop `buffer` (LIFO) else `read_next_token()`. Rewound tokens are NOT re-filtered.
- `rewind(t)`: push onto buffer (used to un-read one token).
- `assert_next()`: next token or `EndOfStream{origin}` when the stream is exhausted (`None`).
- `next_attribute()`: `Attribute` -> `Some`; any other token is rewound and `None`; `Err` propagates; end of stream -> `EndOfStream`.
- `assert_element_start()`: `ElementStart` else `UnexpectedToken{origin, other.span()}`; EOF -> `EndOfStream`.
- `assert_element_end()`: `ElementEnd` (`>` or `/>`) else `UnexpectedToken`; EOF -> `EndOfStream`.
- `assert_element_close()`: skips (recursively) any `Text` whose `text.trim().is_empty()` (any Unicode whitespace, no newline requirement); accepts any `ElementClose` (name not checked); any other token -> `UnexpectedToken{span of that token}`; EOF -> `EndOfStream`.
- `next_text()`: `Text` -> `Some`; any other token is rewound -> `None`; EOF -> `EndOfStream`.

Whitespace filter (token.rs:333): a `Text` token is dropped by the cursor if it **starts with `\n` or `\r`** and `text.trim().is_empty()` (`trim` = Unicode `White_Space`; Go: `strings.TrimFunc(s, unicode.IsSpace)` is equivalent). A whitespace-only text that starts with a space or tab (`" "`, `"  \n"`) is kept as a `Text` token everywhere; whether that is an error depends on the context (see 5/10).

Rust `trim()` set = `U+0009-000D, 0020, 0085, 00A0, 1680, 2000-200A, 2028, 2029, 202F, 205F, 3000`; Go `unicode.IsSpace` covers the same set.

### 2.3 Span and Origin types

`Span{start,end}` byte offsets; `Origin::Root | Origin::Include{path}`; contract: `Origin{Include,Path}`.
`path` is the `path` attribute value exactly as written (`attributes.path` / `path`).
`MrmlCursor::origin()` clones `self.origin`; every error/warning created by a cursor carries that cursor's own origin
(an error raised in an included file has the include origin even while propagating through the parent).

---------------------------------------------------------------------------

## 3. Errors, warnings, ParserOptions

### 3.1 Errors (`prelude/parser/mod.rs:41-92`)

| Variant | Fields | Contract kind | Span |
|---|---|---|---|
| `UnexpectedElement` | origin, position | `unexpected-element` | position |
| `UnexpectedToken` | origin, position | `unexpected-token` | position |
| `MissingAttribute{name}` | origin, position | `missing-attribute` (attribute=name) | position |
| `InvalidAttribute` | origin, position | `invalid-attribute` | position |
| `InvalidFormat` | | `invalid-format` | never constructed |
| `EndOfStream` | origin | `unexpected-eof` | none |
| `SizeLimit` | origin | `size-limit` | never constructed (4 GiB) |
| `ParserError{source: htmlparser::Error}` | origin | `syntax` | none |
| `NoRootNode` | | `no-root-element` | none; origin always root |
| `IncludeLoaderError{source}` | origin, position | `include-load` (path, reason) | position |
| `UnsupportedIncludeKind{kind}` | origin, position | `unsupported-include` (`"html"`/`"css(inline)"`) | position |
| `DepthLimitExceeded` | origin | `depth-limit` | none |

`adjust_positions(offset)` (mod.rs:97) subtracts `offset` (saturating at 0) from the position of the 7 variants that have one; others unchanged.

### 3.2 Warnings (`prelude/parser/output.rs`)

Kinds: `UnexpectedAttribute`, `DuplicateAttribute`, `InlineStyleUnsupported`, `UnexpectedElement`. `Warning{kind, origin, span}`.
`add_warning(kind, span)` (output.rs:49): `span.start/end -= self.source_offset` (saturating), origin = cursor origin, push.
Warnings are only returned on success (`ParseOutput{element, warnings}`); an error discards them.
`finish_sub` on success appends the child's warnings (already in the child's own file coordinates) to the parent's list unshifted. So the warning order is: parent warnings so far, child warnings (in the child's emission order), then the parent's later warnings.

### 3.3 ParserOptions

`ParserOptions{include_loader: Box<dyn IncludeLoader>}`; Default = `NoopIncludeLoader` (every `resolve` -> `not_found(path)`). Go: nil loader == noop.
`MrmlParser{options}`; the loader is called as `self.options.include_loader.resolve(&path)` -> `Result<String, IncludeLoaderError>`.

### 3.4 Entry points / lib.rs

- `mrml::parse_with_options(input, opts)` (lib.rs:72) = `Root::parse_with_options` then `root.element.into_mjml().ok_or(NoRootNode)`. This is what goldengen/the contract uses (section 6).
- `Mjml::parse_with_options` (mjml/parse.rs:276) uses `parse_root`: first token must be an `ElementStart` (any name! `parse_root` ignores which local name; it dispatches to the Mjml parse regardless) - NOT used by the contract.

---------------------------------------------------------------------------

## 4. Limits

### 4.1 Element depth (64)

`MAX_ELEMENT_DEPTH = 64` (prelude/parser/mod.rs:223). `cursor.element_depth` starts at 0 for the root cursor and is **inherited** by `new_child` (so it counts across includes).
`enter_nested()` (mod.rs:336): `element_depth += 1; if element_depth > 64 -> DepthLimitExceeded{origin: cursor.origin}` (no span). `leave_nested()` decrements.
What calls `enter_nested`:

- The generic `Component` impl with children (mod.rs:544-566): called **before** attributes are parsed, for every such element even if self-closed (`<mj-text/>` counts while it is parsed). That covers: `mjml`, `mj-head`, `mj-body`, `mj-attributes`, `mj-style`, `mj-title`, `mj-preview`, `mj-raw`, `mj-section`, `mj-column`, `mj-group`, `mj-wrapper`, `mj-hero`, `mj-table`, `mj-text`, `mj-button`, `mj-navbar`, `mj-navbar-link`, `mj-social`, `mj-social-element`, `mj-accordion`, `mj-accordion-element`, `mj-accordion-title`, `mj-accordion-text`, `mj-carousel`.
- A raw body node (`parse_body_node`, mj_body/parse.rs:75) and a raw `mj-raw` node (`parse_raw_node`, mj_raw/parse.rs:15): only when the node is neither self-closed nor a void element, i.e. after attributes and `>` were read and children are about to be parsed.

NOT counted: leaf components with `()` children (`mj-image`, `mj-divider`, `mj-spacer`, `mj-carousel-image`, `mj-all`, `mj-font`, `mj-breakpoint`), `mj-class`, other mj-attributes elements, `mj-include` (all contexts; it uses `parse_attributes_and_children` directly), void/empty raw nodes.
Corpus calibration: `syntax/depth-64` = `<mjml><mj-body>` + 62 nested `<div>` (innermost has text) is accepted: 1+1+62 = 64. `errors/depth-limit-65` has 63 divs. `errors/depth-limit-in-mj-raw`: `<mj-raw>` is level 3, 70 divs fail.
The error is raised when the 65th level is *entered*, before its attributes/children are tokenized for Components; for raw nodes after the start tag was fully read (so a syntax error inside that start tag wins for raw nodes, the depth error wins for Components).

### 4.2 Include depth (8)

`MAX_INCLUDE_DEPTH = 8` (mod.rs:229). `new_child(origin_path, source)` (mod.rs:272): `include_depth = parent + 1; if include_depth > 8 -> DepthLimitExceeded{origin: Include{path}}` (the origin is the *child's* origin, i.e. the include being opened). Chain of 8 ok, 9th fails (corpus `include/errors/chain-of-9`, cycles end here).
Order inside an include parse: attributes, children, **loader.resolve first**, then wrapping, then `new_child`. So an unloadable file at level 9 reports `include-load`, not `depth-limit`. For head includes `type="css"` and the `html` error never call `new_child` (no depth consumption).

### 4.3 Size limit

`SizeLimit` is declared but never constructed anywhere; ignore. `InvalidFormat` likewise.

---------------------------------------------------------------------------

## 5. Attribute helpers and child-parsing helpers

### 5.1 `parse_attributes_map` (mod.rs:504)

```
result = ordered map (IndexMap, insertion order) name -> Option<String>
while attr = next_attribute()?:
    key = attr.qualified_name()          // "prefix:local" or "local"
    if key not in result: result[key] = attr.value (None for valueless)
    else: add_warning(DuplicateAttribute, attr.span)      // first wins; warning at the LATER attribute's own span
return result
```

Used by every `AttributeMap` component (all body components, mj-body, mj-all, mj-class, mj-attributes elements, raw/Node elements). It never warns about unknown attributes. A valueless first attribute stays `None`; a later duplicate with a value is ignored (+warning).
Duplicate span examples (corpus): `<mj-text color="red" color="blue">` second attr `[43,55]` in the include example; valueless dup `<input disabled disabled />` -> span of the second `disabled` only (`[87,95]`). Spans count bytes (multibyte text before shifts offsets: corpus `warnings/warning-span-multibyte` `[120,132]`).

### 5.2 `parse_attributes_empty` (mod.rs:537) and B12

For elements that take no attributes (`mj-head`, `mj-title`, `mj-preview`, `mj-raw`, `mj-attributes`, and the `()`-attribute `Component`s): `while attr = next_attribute()?: add_warning(UnexpectedAttribute, attr.span)` (B12: every attribute warns; no duplicate check; valueless attributes warn too).

### 5.3 `is_duplicate_attribute(cursor, &mut seen, span)` (mod.rs:524, B16)

For the hand-written attribute parsers (mjml, mj-font, mj-breakpoint, mj-style, all mj-include forms): `if *seen { add_warning(DuplicateAttribute, span); true } else { *seen = true; false }`. The caller ignores the attribute when it returns true (first value wins).
Details per parser (all match on `attr.local`, **the prefix is ignored**, so `x:name` behaves as `name`):

| parser | known attrs | behaviour |
|---|---|---|
| `<mjml>` (mjml/parse.rs:17) | `owa`, `lang`, `dir` | unknown -> `UnexpectedAttribute` (continue). Known: dup -> `DuplicateAttribute`; else value = `attr.value` (a valueless known attr stores `None` and counts as seen; no D27 here). |
| `mj-font` (mj_font/parse.rs:11) | `name`, `href` (with value) | `("name"|"href", Some(v))`: dup check, else store. Anything else (incl. valueless name/href, other names) -> `UnexpectedAttribute`. A valueless known attribute does NOT mark seen (D27), so a later valued one is stored. |
| `mj-breakpoint` (mj_breakpoint/parse.rs:10) | `width` (with value) | same pattern; default otherwise. |
| `mj-style` (mj_style/parse.rs:10) | `inline` | `inline`: dup check (continue if dup), `result.inline = value`; if the value is exactly `"inline"` -> `InlineStyleUnsupported` warning at attr.span (no css-inline feature in the reference build); valueless `inline` stores None, no warning, marks seen. Others -> `UnexpectedAttribute`. |
| mj-include body/head (`parse_attributes`, mj_include/body/parse.rs:148) | `path`, `type` | see 8.1/8.2 |
| mj-include mjml-level / mj-attributes-level (`parse_include_path`) | `path` only | see 8.3/8.4 |

### 5.4 Generic `Component` parse (mod.rs:544-590)

Variant with children (`C: ParseChildren + Default`):

```
enter_nested()?
result = { attributes = parse_attributes()?; ending = assert_element_end()?;
           if ending.empty { (attrs, default) } else { children = parse_children()?; assert_element_close()?; (attrs, children) } }
leave_nested()
```

Variant with `()` children: no depth; `attrs = parse_attributes()?; ending = assert_element_end()?; if !ending.empty { assert_element_close()? }` (so `<mj-image>  </mj-image>` is fine, `<mj-image>x</mj-image>` is `UnexpectedToken` at the text span, `<mj-image><b/></mj-image>` at the element start span).
`assert_element_close` does not check the close name.
`ParseChildren<String>` (mj-title, mj-style; mod.rs:414): `next_text()` once: the first token if it is `Text` (even blank text starting with a space/tab), else empty string and that token is rewound; then `assert_element_close` rejects any other token (comment -> `UnexpectedToken`, element start -> `UnexpectedToken`, conditional comment -> `UnexpectedToken`). Blank text starting with newline is filtered earlier, so `<mj-title>\n</mj-title>` is empty; `<mj-title>\n x</mj-title>` keeps `"\n x"` verbatim.

### 5.5 Body children (`ParseChildren<Vec<MjBodyChild>>`, mj_body/parse.rs:234)

Used by mj-body, mj-section, mj-column, mj-group, mj-wrapper, mj-hero, mj-table and `type="html"` includes. Loop `while let Some(token) = next_token()` (EOF just ends the loop; the following `assert_element_close` then raises `EndOfStream`):

| token | action |
|---|---|
| `Comment` | push `Comment(text)` (the text between the delimiters) |
| `Text` | push `Text(text)` always (including space-only text such as `" "`; only `\n`/`\r`-leading blank text was filtered) |
| `ElementStart{prefix,local}` | `parse_body_child(prefix, local)`: **prefix non-empty -> raw `Node`** named `prefix:local` (B11; never a component); else dispatch on `local` (case-sensitive): `mj-accordion mj-button mj-carousel mj-column mj-divider mj-group mj-hero mj-image mj-include mj-navbar mj-raw mj-section mj-social mj-spacer mj-table mj-text mj-wrapper` -> component; anything else -> raw `Node` (named `local`; `MJ-TEXT`, `mj-title`, `mj-head`, `mj-body` etc. are raw nodes here) |
| `ElementClose` with a **void** local name (`br`, `img`, ...) | stray void end tag: if the name is exactly `br` push `Node("br")` (empty), else drop; keep looping |
| any other `ElementClose` | `rewind` and return the children (so ANY close name ends the container: D28) |
| `ConditionalCommentStart/End` (and any other) | `UnexpectedToken{origin, token span}` |

Raw `Node` parsing (`parse_body_node`, :75): `attributes = parse_attributes_map` (dup warnings), `ending = assert_element_end`; if `ending.empty || is_void_element(local)` -> childless node returned immediately (an open void element like `<br>` or `<img src="x">` never reads a close tag; a following `</br>` is then a stray close handled by the loop above, so `<br></br>` yields two `br`, `<img></img>` one `img`); else `enter_nested`, `parse_children` (same body parser), `leave_nested`, `assert_element_close`. Node tag name = local (no prefix) when reached via `parse(cursor, tag)` with a prefix-less start, `prefix:local` for prefixed starts. The void check always uses the local name.

### 5.6 Raw children / mj-raw / ending tags (`parse_raw_children`, mj_raw/parse.rs:43)

Used for children of `mj-raw`, `mj-text`, `mj-button`, `mj-navbar-link`, `mj-social-element`, `mj-accordion-text`. Loop with `assert_next` (EOF -> `EndOfStream`; so unbalanced HTML in these gives `unexpected-eof`):

| token | action |
|---|---|
| `Comment` | push `Comment` |
| `Text` | push `Text` |
| `ElementStart` | `parse_raw_node(cursor, elt.local, elt.qualified_name())`: node tag keeps the prefix (`o:p`); attributes via `parse_attributes_map`; childless if `/>` or void local; else `enter_nested`, recurse, `leave_nested`, `assert_element_close`. Everything inside is a raw node: `mj-*` names are plain nodes |
| `ElementClose` void name | `br` -> push `Node("br")`, others dropped; continue |
| other `ElementClose` | rewind, return children |
| `ConditionalCommentStart(span)` / `ConditionalCommentEnd(span)` | push `ConditionalComment(span text)` (the marker only, e.g. `<!--[if mso]>`) |
| anything else | `UnexpectedToken` |

So conditional comments are allowed only in raw-children contexts (mj-raw, mj-text, mj-button, ...), rejected as `UnexpectedToken` in body containers, head, mjml, attributes. HTML between `<!--[if mso]>` and `<![endif]-->` is parsed as elements (balanced HTML required).

### 5.7 Other children parsers (quick reference; all `loop { assert_next }` unless noted, EOF -> `EndOfStream`)

| context | accepted | else |
|---|---|---|
| mj-head (`mj_head/parse.rs:19`) | `Comment` (kept); `ElementStart` -> by `local` (prefix ignored): `mj-attributes mj-breakpoint mj-font mj-include mj-preview mj-raw mj-style mj-title`; `ElementClose` -> rewind/return | unknown tag: `UnexpectedElement{position: tag(local) span}`; `Text` (any, even blank space-led), cond. comment: `UnexpectedToken` |
| mj-attributes (`mj_attributes/parse.rs:123`) | `ElementStart`: `mj-include` -> include (8.3); else `mj-all`, `mj-class`, or any other name -> generic `MjAttributesElement` (name = `local`, prefix dropped); `ElementClose` -> return | `Text` (even `" "`), comments, cond. comments: `UnexpectedToken` |
| mj-preview | `Comment`, `Text`, `ElementClose`(return) | everything else `UnexpectedToken` |
| mj-accordion (`mj_accordion/parse.rs`) | `Comment`; `ElementStart` == `mj-accordion-element`; close | other element: `UnexpectedElement{position: ElementStart span incl. '<'}`; `Text`: `UnexpectedToken` |
| mj-accordion-element | `ElementStart` `mj-accordion-text` (last wins) / `mj-accordion-title` (last wins); close | other element `UnexpectedElement` (start span); `Comment`, `Text`: `UnexpectedToken` |
| mj-accordion-title (`Vec<Text>`) | only `Text` tokens via `next_text`, blank ones (trim empty) dropped | the first non-text token is rewound; `assert_element_close` raises `UnexpectedToken` for it |
| mj-carousel / mj-navbar / mj-social | `Comment`; the single child kind (`mj-carousel-image` / `mj-navbar-link` / `mj-social-element`); close | other element `UnexpectedElement` (start span); `Text` `UnexpectedToken` |

Note the position difference: accordion/carousel/navbar/social/accordion-element use the **ElementStart span (`<` included)**; head and mj-include children use the **local-name span**.

---------------------------------------------------------------------------

## 6. Root parse (lib.rs, root/parse.rs, mjml/parse.rs)

### 6.1 `Root::parse_children` (root/parse.rs:7)

The entry used by the contract (`mrml::parse_with_options`). With a fresh root cursor:

```
loop token = next_token():            // None ends the loop
    Comment            -> RootChild::Comment (dropped from the result)
    ElementStart(local == "mjml") -> RootChild::Mjml(Component parse(local))      // prefix ignored: `<x:mjml>` also accepted
    anything else      -> UnexpectedToken{origin: root, position: token.span()}
```

and then `parse_with_options` returns `NoRootNode` if no `Mjml` child was produced (empty input, whitespace only, only comments; corpus `errors/no-root-element-*`). Warnings are the root cursor's.
Observable root rules (they come from the tokenizer states of section 1.2):
- Leading whitespace and a BOM are skipped (BOM shifts all spans by 3). Comments (`<!-- -->`) before and after `<mjml>` are accepted and dropped. A conditional comment marker or a PI before/after the root is `UnexpectedToken`; an XML declaration / DOCTYPE before the root is `UnexpectedToken` (span = that token, `<?xml version="1.0" encoding="UTF-8"?>` = `[0,38]`, `<!DOCTYPE html>` = `[0,15]`).
- A non-`mjml` root element (`<html>`, `<mj-body>`) is `UnexpectedToken` at its ElementStart span (`[0,5]`, `[0,8]`), raised by the Root loop before the element is parsed.
- Text before the root: tokenizer error -> `syntax`. Text/second root/extra close tag after the root: `syntax` (tokenizer `AfterElements`), unless the unclosed-void-depth quirk of section 1.2 keeps the tokenizer from reaching `AfterElements`; then trailing non-blank text is `UnexpectedToken` at the text span, a second `<mjml>` is parsed (first one wins for `into_mjml`), trailing blank text starting with `\n`/`\r` is dropped by the cursor filter (CRLF after root: mrml issue #654 fix).
- Input ending before `</mjml>` (or any element left open): `EndOfStream` -> `unexpected-eof` (no span). Input ending inside the root start tag (`<mjml`, `<mjml a`) is also `unexpected-eof`; ending right after `<mjml ` is `syntax`.

### 6.2 `<mjml>` element (mjml/parse.rs)

`Mjml = Component<MjmlTag, MjmlAttributes, MjmlChildren>`: generic `Component` (depth +1), attributes via the custom `parse_attributes` of 5.3, children via `ParseChildren<MjmlChildren>` (mjml/parse.rs:80). `MjmlChildren{head: Option, body: Option}`.

```
loop token = assert_next()?:                                  // EOF -> EndOfStream
  ElementClose where close.local == "mjml" -> rewind; return children   // only this name; prefix ignored
  Text where text.trim().is_empty()        -> ignore                   // any blank text, incl. space-led
  Comment                                  -> ignore (not stored)
  ElementStart with non-empty prefix       -> add_warning(UnexpectedElement, start.span); parse as body child (B11, result discarded)
  ElementStart:
     "mj-head"    -> children.head = Some(parse mj-head)               // later head replaces earlier, silently
     "mj-body"    -> children.body = Some(parse mj-body)
     "mj-include" -> section 8.4                                        // merge_include_children: head/body replace
     anything else-> add_warning(UnexpectedElement, start.span)  then parse it as an MjBodyChild and discard it   // D6: warnings inside are still reported, after this one
  anything else (non-blank Text, other ElementClose, ConditionalComment*) -> UnexpectedToken{span}
```

Notes:
- `start.span` includes `<` (`<mj-style` = `[start,start+9]`; corpus: `<mj-section>` after `<mjml>\n  ` -> `[9,20]`).
- The ignored element is parsed with the full body parser (components are validated, raw `Node` for unknown tags including `mj-title`, `mj-style`; nested errors still fail the parse; nested warnings are recorded).
- A close tag with another name directly under `<mjml>` (`</mj-body>` stray) -> `UnexpectedToken` at the close span.
- Duplicate head/body: no warning, last wins.
- The order of head/body is irrelevant (body before head parses).

### 6.3 `mj-head`, `mj-body`

- `mj-head`: `Component<(), Vec<MjHeadChild>>` -> attributes: each warns `UnexpectedAttribute`; children per table 5.7. Unknown child -> hard error `UnexpectedElement` at the local-name span (corpus `errors/unexpected-element-mj-text-in-head`).
- `mj-body`: `Component<AttributeMap, Vec<MjBodyChild>>` (5.5). Empty body ok.

---------------------------------------------------------------------------

## 7. Include machinery (shared by all four contexts)

### 7.1 Wrapping and the child cursor

Every loaded file goes through the same steps (shown for the body context, mj_include/body/parse.rs:281-340):

```
content  = loader.resolve(path)                       // Err -> IncludeLoaderError{origin: cursor.origin, position: <see 11>, source}
wrapped  = "<mrml-fragment>" + content + "</mrml-fragment>"      // offset = 15
            // mjml-level include: "<mjml>" + content + "</mjml>" // offset = 6
sub      = cursor.new_child(path, wrapped)?           // include_depth+1 check (4.2); origin = Include{path}; element_depth inherited;
sub.set_source_offset(offset)
res = {  sub.assert_element_start()?       // the wrapper start tag
         sub.assert_element_end()?         // its '>'
         children = <context children parser>(sub)?
         sub.assert_element_close()?       // consumes whatever close tag comes next (any name)
         Ok(children) }
children = cursor.finish_sub(sub, res)?
```

Properties the port must reproduce:

- `sub` has its own tokenizer over `wrapped` (own B4 tracker, own depth, fresh state; a BOM inside `content` is not skipped, see 1.9).
- The loaded content is never tokenized beyond what the children parser pulls. The children parser stops at the first `ElementClose` (ANY name). So extra close tags in the file silently truncate the include (everything after the stray `</x>` is ignored without error), and an unclosed element in the file swallows the wrapper's `</mrml-fragment>` as its own close and then fails with `EndOfStream` (`unexpected-eof`, origin = Include).
- Tokenizer errors inside the include are `ParserError` with origin = Include{path} (`syntax`).
- The wrapper start tag itself consumes no `enter_nested` level; its children are at the including element's `element_depth`.
- An include cursor's tokenizer is not in "fragment" mode: depth counting begins at the wrapper (depth 1), the file's content is at depth >= 1, the wrapper close ends it.

### 7.2 Span correction (B2) exactly

`set_source_offset(offset)`; `add_warning` subtracts `source_offset` (saturating) from warning spans at creation; errors keep raw spans and are corrected in `finish_sub` (mod.rs:307):

```
finish_sub(self, sub, res):
  Ok(v)  -> self.warnings.extend(sub.warnings)        // already in sub's own coordinates, never shifted again
            return Ok(v)
  Err(e) -> e = if sub.nested_error { e } else { e.adjust_positions(sub.source_offset) }   // saturating subtraction on start AND end
            self.nested_error = true                  // flag on the PARENT cursor: an error from an include is propagating through it
            return Err(e)
```

Result: every span in a warning/error is a byte offset into the file named by its `Origin`, at every depth. Equivalent Go implementation (simplest, behaviour-identical): give each cursor an `offset` and make every span creation do `start = max(0, start-offset); end = max(0, end-offset)` (both warnings and error positions) at the moment the warning/error is built; then no `finish_sub` adjustment and no `nested_error` flag is needed. (Positions inside the wrapper prefix saturate to 0, positions in the wrapper suffix become len(content)+k; the corpus only has `[0,0]`-style cases from authoring, not goldens.)
Origin never changes while propagating. `DepthLimitExceeded` from `new_child` has origin = the would-be child.
Corpus-verified (patched): `warnings/body-depth-2` `[43,55]` in `inner.mjml`; `include/errors/depth-2-head-parse-error` `[41,49]`; `include/errors/depth-2-error-after-nested-include` (error in the middle file after a successful nested include is shifted once).

### 7.3 Include chains and loader invocation

- The loader is always called with the `path` attribute value verbatim (D8). It is called after the include's own attributes and (for open/close form) children/close tag were parsed, so errors in those come first.
- `include_depth` counts nesting of *loaded* files (including `<mjml>`-level and mj-attributes includes, `type="html"` body includes). Inline children (no load) don't count. Cycles end at the 9th load with `depth-limit`, origin = that include's path.
- `element_depth` is shared along the chain (4.1; corpus `include/errors/element-depth-across-includes`).

---------------------------------------------------------------------------

## 8. mj-include in each context (the D9-D11 rules, B16, B17)

Common: the tag span `tag` passed in is the **local-name span** (`mj-include` without `<`). Attribute matching uses `attr.local` (prefix ignored). The `type` / `path` values are not decoded.

### 8.1 Body context (`mj_include/body/parse.rs`; reached from mj-body and every body container via `MjBodyChild::MjInclude`, mj_body/parse.rs:184)

`ParseElement<MjIncludeBody>` (line 281):

1. `parse_attributes_and_children(cursor, &tag)` (NOT `enter_nested`):
   - attributes (`parse_attributes`, :148) in source order:
     - `path` with value: `is_duplicate_attribute` -> else store (first wins).
     - `type` with value: duplicate -> `DuplicateAttribute` warning at attr.span, and the duplicate value is **not validated**; first occurrence: `html` -> Html, `mjml` -> Mjml, anything else (case-sensitive, incl. `css`, `MJML`, empty) -> **hard `InvalidAttribute` immediately, position = the value span (inside the quotes)**.
     - anything else, including `path`/`type` **without a value** (valueless), and any other attribute name -> `UnexpectedAttribute` warning at attr.span. A valueless `path` is not marked seen, so a later `path="x"` is accepted.
     - after the loop: no path -> `MissingAttribute{"path", position: tag span}`. Default kind = Mjml.
   - `ending = assert_element_end`. `/>` -> no children.
   - Open form: children via `ParseChildren<Vec<MjIncludeBodyChild>>` (:204), then `assert_element_close`:
     - `Comment` -> comment child; `Text` (anything that survived the `\n`/`\r` blank filter, e.g. `" "`) -> text child; `ElementStart` -> only the mj-* components `mj-accordion mj-button mj-carousel mj-column mj-divider mj-group mj-hero mj-image mj-navbar mj-raw mj-section mj-social mj-spacer mj-table mj-text mj-wrapper`; **`mj-include` and any other tag (raw HTML) -> `UnexpectedElement{position: tag span}`**; `ElementClose` -> return; other tokens (conditional comments) -> `UnexpectedToken`. (Prefix is ignored here: `<o:mj-text>` counts as `mj-text`; B11 applies only to body-child parsing.)
2. `if children.is_empty()` -> load (D9): `resolve(path)` -> `IncludeLoaderError{origin, position: tag span}`; wrap in `<mrml-fragment>`; then by kind:
   - `Mjml`: `sub` children parsed with the same `Vec<MjIncludeBodyChild>` parser as above (so a top-level `<div>` or `<mj-include>` in the file is `UnexpectedElement` with origin = Include, span = local-name span in the file; D11). Text and comments at top level are kept (blank text not starting with `\n`/`\r` becomes a text child, e.g. `" <mj-text/>"`).
   - `Html` (D10): `sub` children parsed with the **body-child parser** `Vec<MjBodyChild>` (raw HTML, text, nested `mj-include`, stray void closes all fine; unknown tags are raw nodes) and wrapped into a default `mj-wrapper` (`MjWrapper::new(Default::default(), children)`).
   - Non-empty inline children: nothing is loaded; the children are used as is (kind retained, no validation of `path`, nothing resolved). A single space or a comment inside `<mj-include path="x"> </mj-include>` makes it non-empty; `\n   ` blank text is filtered out so it loads (corpus `include/body/open-close-space-no-load`, `open-close-newline-loads`, `with-children-no-load`).
3. Result `MjIncludeBody{attributes{path,kind}, children}`; includes never create AST nodes of their own beyond this wrapper node (rendering inlines the children).

Gotchas: an `mj-include` written directly in the included mjml-kind file is rejected, but one nested inside an element (`<mj-section><mj-column><mj-include .../>`) is loaded because those elements use the body-child parser. Note this also holds for `mj-include` directly inside `mj-column`/`mj-section` in the *root* document: it is a body child (loads, kind default Mjml).

### 8.2 Head context (`mj_include/head/parse.rs`; from `mj-head` via `MjHeadChild::MjInclude`)

Same skeleton with `MjIncludeHeadKind`: `html`, `mjml`, `css` (css = `Css{inline:false}`; `css-inline` kind unreachable from MJML). Attribute rules as 8.1 (`type` invalid -> `InvalidAttribute` at value span; `css-inline="inline"` or any other attribute -> `UnexpectedAttribute`).
Inline children parser `Vec<MjIncludeHeadChild>` (:152): `Comment` -> kept; `Text` -> kept (any surviving text, even `" "`); `ElementStart` -> `mj-attributes mj-breakpoint mj-font mj-preview mj-raw mj-style mj-title` (NOT `mj-include`), else `UnexpectedElement{tag span}`; `ElementClose` -> return; else `UnexpectedToken`.
If children are empty: `resolve(path)` first (errors -> `include-load` even for `type="html"`), then:
- `css`: the **raw file content** becomes `[MjStyle(content)]` (no wrapper, no tokenization, no depth/`new_child`, content verbatim, any bytes).
- `mjml`: wrapped sub parse with the head-include children parser (no nested `mj-include` allowed there: `UnexpectedElement`; nested mj-style/mj-title/etc. fine).
- `html`: `UnsupportedIncludeKind{kind:"html", position: tag span}` (raised after loading; D4).
Non-empty inline children: used as is, kind not checked (`type="html"` with children is accepted; `type="css"` with text children uses the text as is).

### 8.3 mj-attributes context (`mj_attributes/parse.rs:48-110`)

`parse_include_path` (:48): loop attributes: `local == "path"` -> `is_duplicate_attribute`, else `path = attr.value` (`None` for valueless, but marks seen!, so a valueless `path` followed by `path="x"` yields a duplicate warning and still `MissingAttribute`); every other attribute (including `type`) -> `UnexpectedAttribute`. No path -> `MissingAttribute{"path", tag span}`.
Then `ending = assert_element_end`. Open form (B17): `children = parse_children` (mj-attributes children parser, so nested includes inside are expanded and text/comments are `UnexpectedToken`, incl. `" "`), `assert_element_close`, and **only if children is non-empty are they returned**; if empty (or `/>`) it falls through to loading.
Load: `resolve` (error position = tag span), wrap `<mrml-fragment>`, sub parse `Vec<MjAttributesChild>` (same parser, nested `mj-include` allowed recursively, include depth counted), result spliced into the parent's child list (`result.extend`); no node for the include.

### 8.4 Directly under `<mjml>` (`mjml/parse.rs:109-139`, D11)

`parse_include_path` (:48, same rules as 8.3: `path` first-wins with B16 duplicate warning, valueless path stores None and marks seen, others including `type` -> `UnexpectedAttribute`; missing -> `MissingAttribute{"path", tag(local) span}`).
Then `ending = assert_element_end?; if !ending.empty { assert_element_close? }`: inline children are NOT supported here (non-blank text -> `UnexpectedToken` at the text span; any element -> `UnexpectedToken` at its ElementStart span; blank text is skipped; `</x>` any name closes).
Always loads: `resolve` error -> `IncludeLoaderError{origin, position: start.span (the ElementStart span, **including `<`**, e.g. `[9,20]`), source}`. Wrap with `<mjml>`/`</mjml>` (offset 6), `new_child`, `sub` parsed with `ParseChildren<MjmlChildren>` (section 6.2, so nested `mj-include`, `mj-head`, `mj-body`, comments, blank text, unknown tags with warning), `assert_element_close`, `finish_sub`, then `merge_include_children`: `if included.head { children.head = Some(..) }`, same for body (replace wholesale; last one wins in document order; no AST node).
A partial file that itself starts with `<mjml>`: the inner `<mjml ...>` is an unknown element in the sub's mjml children parser -> `UnexpectedElement` **warning** at `start.span` (shifted: `[0,5]` for a partial that begins with `<mjml>`), its content parsed as raw node and dropped.
A partial whose top level is `mj-body`/`mj-head` replaces; a partial with raw/other top-level elements yields one warning per element and is dropped; non-blank text at the top level of the partial is `UnexpectedToken` (origin = Include).

### 8.5 Summary table

| Context | `type` | inline children | no content (`/>` or blank) | nested include inside loaded file | error spans |
|---|---|---|---|---|---|
| under `<mjml>` | none (warns) | not allowed (error) | loads | yes (top-level) | loader: ElementStart span incl. `<`; missing path: local name |
| mj-head | mjml/css/html (html = error after load) | allowed (child kinds listed 8.2), prevents load | loads | no (UnexpectedElement) | all: local name span |
| mj-attributes | none (warns) | allowed (attributes children), non-empty prevents load | loads (B17) | yes (spliced) | all: local name span |
| body containers | mjml (default) / html | allowed (mj-* only), prevents load | loads | mjml kind: only nested inside elements; html kind: anywhere | local name span; invalid type: value span |

---------------------------------------------------------------------------

## 9. Loaders

Trait: `IncludeLoader::resolve(&self, path: &str) -> Result<String, IncludeLoaderError>` where `IncludeLoaderError{path, reason: io::ErrorKind, message: Option<&'static str>, cause}`. Contract mapping (README): message `"unable to find a compatible resolver"` -> `no-matching-loader`; else `ErrorKind::NotFound` -> `not-found`; anything else -> `unreadable`. `LoaderError.Path` = `IncludeLoaderError.path` (the path as passed in).

- **Noop** (`noop_loader.rs`, the default; Go: nil `IncludeLoader`): always `not_found(path)`.
- **Memory** (`memory_loader.rs`): `Map<String,String>` exact key lookup (no normalization, no extension fallback, `./a.mjml != a.mjml`); miss -> `not_found(path)`.
- **Multi** (`multi_loader.rs:110-140`): items in insertion order, filter `StartsWith{value}` (`path.starts_with(value)`, prefix NOT stripped) or `Any`; the **first** item whose filter matches is final (its failure is returned; later items are not tried). No match -> `not_found(path).with_message("unable to find a compatible resolver")` (`no-matching-loader`); includes a multi loader with no routes. Go `LoaderRoute{Prefix:"" }` = Any; `Loader == nil` = a noop inside a route -> `not-found`.
- **Local** (`local_loader.rs`): `build_path(url)`:
  1. `root = self.root.canonicalize()`; failure -> `IncludeLoaderError::new(url, err.kind())` (missing root = NotFound).
  2. `path = root_unresolved.join(url.trim_start_matches("file:///"))`: strips the prefix `file:///` **repeatedly**; `join` with a remainder that is absolute (e.g. `file:////etc/x` -> `/etc/x`) discards the root.
  3. `path.canonicalize()` (resolves `..` and symlinks; missing file -> NotFound; other io kinds, e.g. a component that is a file, are not NotFound -> `unreadable`); then `path.starts_with(&root)` (component-wise) else `IncludeLoaderError::new(url, NotFound)` (escaping the root = not-found). Errors there get message "the path should stay in the context of the loader".
  4. `fs::read_to_string(path)`: any error (directory, not valid UTF-8, permission) -> `IncludeLoaderError::new(url, InvalidData)` -> `unreadable`.
  Empty path / path resolving to the root dir -> directory -> `unreadable`. `..` is allowed while the resolved result stays inside the root (D8).
- HTTP loaders are excluded from the contract.

---------------------------------------------------------------------------

## 10. Per-element parse table (brief; components are covered elsewhere)

"attrs" = attribute handling; "kids" = children; D = counts toward the 64 depth limit.

| Element | Parse function | attrs | kids | D |
|---|---|---|---|---|
| `mjml` | generic Component | custom: owa/lang/dir, others warn, dup warn | custom MjmlChildren (6.2) | yes |
| `mj-head` | generic | none (each attr warns) | head children (5.7) | yes |
| `mj-body` | generic | map (dup warns) | body children (5.5) | yes |
| `mj-attributes` | generic | none | attributes children (5.7); include (8.3) | yes |
| `mj-all` | generic `()` | map | none (non-blank content -> UnexpectedToken) | no |
| `mj-class` | custom (mj_attributes_class/parse.rs) | map; `name` removed from map; valueless/missing `name` -> `MissingAttribute{"name", tag span}` (checked right after attributes, before the end tag); dup name warns | none (any content -> UnexpectedToken; D1) | no |
| other tag in mj-attributes | custom (mj_attributes_element/parse.rs) | map | none | no |
| `mj-breakpoint`, `mj-font` | generic `()` w/ custom attrs (5.3) | custom | none | no |
| `mj-style` | generic String | custom `inline` | String (5.4) | yes |
| `mj-title` | generic String | none | String | yes |
| `mj-preview` | generic OneOrMany | none | Comment/Text only | yes |
| `mj-raw` | generic | none | raw children (5.6) | yes |
| `mj-section`, `mj-column`, `mj-group`, `mj-wrapper`, `mj-hero`, `mj-table` | generic | map | body children (5.5) | yes |
| `mj-text`, `mj-button`, `mj-navbar-link`, `mj-social-element`, `mj-accordion-text` | generic | map | raw children (5.6) | yes |
| `mj-image`, `mj-divider`, `mj-spacer`, `mj-carousel-image` | generic `()` | map | none (blank ok, other content `UnexpectedToken`) | no |
| `mj-accordion`, `mj-accordion-element`, `mj-accordion-title`, `mj-carousel`, `mj-navbar`, `mj-social` | generic | map | see 5.7 | yes |
| `mj-include` | custom, per context (8) | custom | per context | no |
| unknown in body | `parse_body_node` | map | body children | only when it has children |
| unknown in mj-raw/mj-text | `parse_raw_node` | map | raw children | only when it has children |
| unknown in mj-head | error `UnexpectedElement` (tag span) | | | |
| unknown directly under `<mjml>` | warning `UnexpectedElement` (start span) + parsed as body child, discarded | | | |

Unknown attributes are silent on every map-attribute element; they warn (`unexpected-attribute`) only on: `mjml`, `mj-head`, `mj-title`, `mj-preview`, `mj-raw`, `mj-attributes`, `mj-font`, `mj-breakpoint`, `mj-style`, `mj-include` (all contexts), and on valueless known attributes of mj-font/mj-breakpoint/mj-include path&type (body/head).

---------------------------------------------------------------------------

## 11. Which span each error/warning uses (cheat sheet)

| Site | Span |
|---|---|
| `UnexpectedToken` (any) | the token's span: Text = text, Comment = whole comment, ElementStart = `<name` (incl. `<`), ElementEnd = `>`/`/>`, ElementClose = `</x>`, ConditionalComment = marker only, Declaration/PI/Cdata/Doctype = whole construct |
| `UnexpectedElement` error: mj-head child, mj-include children (head/body kinds) | tag(local) name span |
| `UnexpectedElement` error: mj-accordion / -element / mj-carousel / mj-navbar / mj-social child | ElementStart span (`<` included) |
| `UnexpectedElement` warning (under `<mjml>`, also prefixed element) | ElementStart span (`<` included) |
| `MissingAttribute` (mj-include in every context, mj-class `name`) | tag(local) name span |
| `InvalidAttribute` (include `type`) | value span inside the quotes |
| `IncludeLoaderError` | body/head/attributes: tag(local) name span; `<mjml>`-level: ElementStart span incl. `<` |
| `UnsupportedIncludeKind` | tag(local) name span |
| `UnexpectedAttribute` / `DuplicateAttribute` / `InlineStyleUnsupported` warnings | the attribute token span (name through closing quote; valueless = name) |
| `EndOfStream`, `ParserError`, `NoRootNode`, `DepthLimitExceeded`, `SizeLimit` | none |

---------------------------------------------------------------------------

## 12. Verified examples and gotchas

Spans verified against the goldens in `acceptance/testdata/cases`:

| Input (excerpt) | Result |
|---|---|
| `<!DOCTYPE html>\n<mjml>...` | `unexpected-token` `[0,15]` |
| `<?xml version="1.0" encoding="UTF-8"?>\n<mjml>` | `unexpected-token` `[0,38]` |
| `<mj-raw><?php echo 1; ?></mj-raw>` (at offset 31) | `unexpected-token` `[31,47]` (PI span) |
| `<mj-text><![CDATA[x < y]]></mj-text>` | `unexpected-token` span of the whole CDATA `[71,88]` |
| `<!--[if mso]><div>x</div><![endif]-->` directly in mj-body | `unexpected-token` `[23,36]` (13-byte marker) |
| `<html><body></body></html>` | `unexpected-token` `[0,5]` |
| `<mj-body>...` as the root | `unexpected-token` `[0,8]` |
| `<mjml>\n  <mj-section>...` | warning `unexpected-element` `[9,20]` |
| `<mjml>\n  <mj-include path="page.mjml" />` no loader | `include-load` `[9,20]` (with `<`); body-level `[24,34]` (name only) |
| `type="css"` on a body include | `invalid-attribute` at the value `css` span |
| `<mj-text>日本語</mj-text>\n<mj-text color="red" color="blue">` | `duplicate-attribute` `[120,132]` (byte offsets) |
| `<input disabled disabled />` in mj-text | `duplicate-attribute` span of 2nd `disabled` `[87,95]` |
| include depth 2: `<mj-text color="red" color="blue">` in inner.mjml after `<mj-text>ok</mj-text>\n` | `[43,55]`, origin include `inner.mjml` |

Gotchas that are easy to get wrong:

1. **Blank-text rule** (2.2): only text that *starts* with `\n`/`\r` and is all Unicode whitespace is dropped by the cursor. A blank text that starts with a space or tab (`" "`, `" \n"`) is a real `Text` token. It is kept as a child in body, raw, mj-preview, mj-include-body and mj-include-head contexts; it is ignored by `<mjml>` children and by `assert_element_close`; and it is an `UnexpectedToken` in contexts whose children parser has no `Text` arm: mj-head, mj-attributes (and include children there), mj-accordion, mj-accordion-element, mj-carousel, mj-navbar, mj-social. So `<mj-head> <mj-title>` fails but `<mj-head>\n <mj-title>` is fine (`"\n "` is dropped).
2. Text containing non-whitespace keeps its leading newline/whitespace verbatim.
3. Close tag names are never compared (D28), with exactly these exceptions: `<mjml>` children stop only on a close named `mjml`; the stray-void handling looks at void names; the tracker looks at void names. A mismatched close in body/raw containers just closes the innermost container.
4. Namespaces: prefix is honoured only for (a) body children (raw node `prefix:local`), (b) children of `<mjml>` (warning), (c) raw node names and attribute names (`prefix:local` keys). Everywhere else (`mj-head` children, accordion/navbar/... children, mj-attributes children, mj-include children, `Root` `mjml`) `local` alone is used, so `<x:mj-title>` in mj-head is an `mj-title`.
5. Attribute-name matching for hand-written parsers uses `local` only (prefixes ignored); the generic map uses `prefix:local` as the key.
6. Valueless attributes: stored as `None` in maps; ignored (with warning) by mj-font/mj-breakpoint/mj-include path&type in body/head; `mjml` accepts them (`None`, counts as seen); mj-attributes/mjml-level include `path` valueless -> `MissingAttribute` but marks seen.
7. Warnings are lost when parsing fails; errors win over warnings; nothing is reported for an include that failed.
8. After any tokenizer error mrml stops immediately (error returned); there is no recovery.
9. `Text` positions are the text span; for `UnexpectedToken` on text in a mixed-content element the span is the *whole* text run (e.g. `<mjml>Hello</mjml>` -> `[6,11]`).
10. The void-depth quirk of 1.2 (unclosed `<br>`, `<img>`, `<hr>` in mj-text/mj-raw leave tokenizer depth high): mrml root and includes still work because the parse functions stop on `ElementClose` tokens regardless of depth. Only the post-root checks change (1.2, 6.1).
11. `Mjml::parse_with_options` (CLI path) differs from `mrml::parse_with_options`: it does not skip comments before the root and takes any first element as the root. The contract is the crate-level function.
12. mj-include in body/head/attributes with inline content never calls the loader (even for missing files); an include directly under `<mjml>` always does.
13. The `enter_nested` placement means `<mj-text/>` counts depth while a self-closed `<div/>` or `<br>` does not.
14. mj-class: duplicate `name` -> first wins with warning, and the `name` is extracted from the map after all attributes are read; valueless `name` is `MissingAttribute`.

---------------------------------------------------------------------------

## 13. Suggested Go structure

```go
type tokKind int  // ElementStart, Attribute, ElemEndOpen, ElemEndEmpty, ElemClose, Text, Comment, CondStart, CondEnd,
                  // plus Declaration, PI, Doctype, Cdata, Entity (for UnexpectedToken only)
type token struct { kind tokKind; span Span; prefix, local Span; value *Span /*attr*/; text Span }

type tokenizer struct { src string; pos, end int; state int; depth int; fragment bool }   // 1.2, 1.3, 1.4 verbatim
type tracker struct { depth, openVoids int; lastStartVoid, fragment, afterRoot bool }       // 1.7

type cursor struct {
    tz *tokenizer; src string; tr tracker
    buf []mtoken            // LIFO pushback
    origin Origin
    warnings []Warning
    offset int              // wrapper length; spans are saturating-subtracted at creation (7.2)
    elementDepth, includeDepth int
}
```

Implementation checklist:

1. Tokenizer: exact state machine of 1.2, `isXMLChar` check on text/comment/attribute-value/cdata/pi content, name rules of 1.5, conditional comment recognition order of 1.4 (return syntax error instead of panicking), the `]]>` rule, BOM skip with absolute offsets.
2. `readNextToken`: tokenizer -> tracker (may swap tokenizer) -> convert (reject Decl/PI/Doctype/Cdata/Entity as `UnexpectedToken{span}`) -> drop blank `\n`/`\r`-led text.
3. Map tokenizer errors to `ParseError{Kind: ErrSyntax, Origin: cursor.origin}`; map end of tokens in any `assert*` to `ErrUnexpectedEOF`.
4. One generic helper pair `parseAttrsMap` (first-wins, qualified key, dup warning at attr span) and `isDuplicate(seen *bool, span)`.
5. Build body/raw/head/attributes/mjml/include children parsers as in 5-8 with the exact token arms (they are small loops).
6. `newChild(path, wrapped)`: includeDepth+1 > 8 -> `ErrDepthLimit` with `Origin{Include:true, Path:path}`; inherits elementDepth; offset = len(wrapper open tag).
7. Include steps in the exact order of 7.1 (attributes -> children -> resolve -> wrap -> new_child -> parse -> merge).
8. Loader error to `ParseError{Kind: ErrIncludeLoad, Err: *LoaderError}` where `LoaderError.Reason` follows section 9 (the multi-loader no-match carries `LoaderNoMatchingLoader`; the contract says implementations return `*LoaderError` themselves).
9. Warnings only returned on success, in emission order (section 3.2).
