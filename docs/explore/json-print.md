# mrml JSON AST + MJML printer: exact behaviour for the Go port

`SRC` = tools/goldengen/vendor/mrml/packages/mrml-core/src (patched mrml). Verified against goldens in json/*, print/* and syntax/depth-64. Items marked (serde-derived) come from reading serde source, not goldens.

## 0. Shape of the code
- Every typed element is `Component<Tag, Attributes, Children>` (`prelude/mod.rs:10-14`): `type`, optional `attributes`, optional `children`.
- Generic JSON in `prelude/json.rs`; generic print in `prelude/print.rs`.
- Special serializers: `mjml/json.rs`, `mj_accordion_element/json.rs`, `mj_attributes_element/json.rs`, `conditional_comment/json.rs`, `text/json.rs`, `mj_preview` (OneOrMany).
- `Document.JSON()` = `serde_json::to_string(&Mjml)`. Print = `Mjml::print_dense/print_pretty` (goldengen main.rs:901-908). FromJSON = `serde_json::from_str::<Mjml>` (main.rs:841); every failure is invalid-json.

## 1. JSON serialization

### 1.1 Generic component (`prelude/json.rs:126-170`)
Compact object, key order: `"type"` always; `"attributes"` iff has_attributes; `"children"` iff has_children. Applies to typed components and generic Node (omit empty attrs map / empty children vec).

has_attributes/has_children: `()` never; AttributeMap iff non-empty; Vec iff non-empty; String iff non-empty (comment, mj-title, mj-style); OneOrMany: One always, Many iff non-empty; struct attributes per table.

### 1.2 AttributeMap
`IndexMap<String, Option<String>>`; object in insertion order; None -> null. Decode: object only; values string or null (other types error). Duplicate keys: last value wins at first key's position (`attributes/duplicate-key`). `"attributes":{}` accepted, omitted on output. `null` for the whole attributes field is an error for AttributeMap and struct attributes; accepted only where Attributes is `()`.

### 1.3 Per-element table
| element | attributes | children | notes |
|---|---|---|---|
| mjml | MjmlAttributes {owa, lang, dir} | head then body array | 1.4 |
| mj-head | () | Vec<MjHeadChild> | |
| mj-body | AttributeMap | Vec<MjBodyChild> | |
| comment | () | String | `{"type":"comment","children":"x"}`; empty -> `{"type":"comment"}` |
| text | | | bare JSON string |
| conditional comment | | | bare JSON string |
| generic node | AttributeMap | Vec<Child> | any tag |
| mj-attributes | () | Vec<MjAttributesChild> | |
| mj-all | AttributeMap | () | |
| mj-class | {name, #[flatten] others} | () | attributes ALWAYS emitted: `{"name":..., others...}` |
| mj-element | custom | none | `{"type":"mj-element","name":"..","attributes":{..}?}`; name always, attributes iff non-empty |
| mj-breakpoint | {width} | () | attributes iff width non-empty |
| mj-font | {name, href} | () | attributes ALWAYS (B13) |
| mj-preview | () | OneOrMany<MjPreviewChild> | bare string, bare comment object, or array |
| mj-raw | () | Vec<MjRawChild> | |
| mj-style | {inline: Option<String>} | String | attributes iff inline Some |
| mj-title | () | String | |
| mj-include (head) | {path, type?} always | Vec<MjIncludeHeadChild> | 1.5 |
| mj-include (body) | {path, type?} always | Vec<MjIncludeBodyChild> | 1.5 |
| mj-accordion | AttributeMap | Vec<{Comment, MjAccordionElement}> | |
| mj-accordion-element | AttributeMap | custom | 1.6 |
| mj-accordion-title | AttributeMap | Vec<Text> | strings only |
| mj-accordion-text | AttributeMap | Vec<MjRawChild> | |
| mj-button, mj-column, mj-group, mj-hero, mj-section, mj-table, mj-wrapper | AttributeMap | Vec<MjBodyChild> | |
| mj-carousel | AttributeMap | Vec<{Comment, MjCarouselImage}> | |
| mj-carousel-image, mj-divider, mj-image, mj-spacer | AttributeMap | () | leaves |
| mj-navbar | AttributeMap | Vec<{Comment, MjNavbarLink}> | |
| mj-navbar-link, mj-social-element, mj-text | AttributeMap | Vec<MjRawChild> | |
| mj-social | AttributeMap | Vec<{Comment, MjSocialElement}> | |

### 1.4 mjml root (`mjml/mod.rs:19-27`, `mjml/json.rs`)
- MjmlAttributes serialize order owa, lang, dir; each skipped if None. Printer order is dir, lang, owa.
- Decode: derived struct, no deny_unknown_fields: unknown keys dropped (not validated, see 1.11); values string or null (null = absent); `"lang":""` kept. Duplicate keys inside this struct are an error. (serde-derived) attributes may also be a 3-element array [owa,lang,dir].
- children: array only (`{}`, null, string error). Each element untagged {MjHead, MjBody}; later head/body replaces earlier; output always head then body. Anything else error. `children:[]` and `attributes:{}` accepted and dropped. Empty head/body are kept (Some(empty)).

### 1.5 mj-include
Head (`mj_include/head/mod.rs`): attributes `{path, type}`; serialize path, then type if not Mjml. kind externally tagged snake_case: Mjml omitted; Html `"type":"html"`; Css `"type":{"css":{"inline":false}}`. Decode: path required; type optional default mjml; accepted `"mjml"`, `"html"`, `{"css":{"inline":bool}}` (serde-derived also `{"mjml":null}`, `{"html":null}`, `{"css":[true]}`; map with 0 or 2+ keys error). String `"css"` error. Unknown keys ignored; duplicates error. attributes required (missing = error; head has no fallback). Children untagged order: Comment, MjAttributes, MjBreakpoint, MjFont, MjPreview, MjRaw, MjStyle, MjTitle, Text (no nested include). Children omitted if empty.

Body (`mj_include/body/mod.rs`): kind "mjml" (default, omitted) or "html"; "css" error; `{"html":null}` accepted; explicit "mjml" dropped on output. Children: Comment, MjAccordion, MjButton, MjCarousel, MjColumn, MjDivider, MjGroup, MjHero, MjImage, MjNavbar, MjRaw, MjSection, MjSocial, MjSpacer, MjTable, MjText, MjWrapper, Node<MjBodyChild>, Text (nested mj-include becomes Node). If the body include fails its own variant, body fallback makes it a generic Node (re-serializes identically, prints as Node).

Other contexts: mj-include inside raw-child contexts is a generic Node; in accordion/carousel/navbar/social/attributes/under mjml: error or a fallback of an enclosing element.

### 1.6 mj-accordion-element
Serialize children: title (if Some) then text (if Some). Decode from array of untagged {Comment, MjAccordionText, MjAccordionTitle}; comments dropped; later title/text replace earlier. Other elements error (fall back at nearest body-context ancestor). Title children are strings only.

### 1.7 mj-attributes children
Untagged order: mj-all, mj-class, MjAttributesElement.
MjAttributesElement hand-written visitor (`mj_attributes_element/json.rs:37-56`): keys type, name, attributes in any order; type optional but if present must equal "mj-element" (non-string error); name default ""; attributes default empty; other keys error; duplicates NOT errors (last wins, attributes replaces whole map). So `{}` decodes as mj-element. Missing name prints `< color="red" />`.
mj-class: name required non-null string; others collected (null allowed; last-wins-first-position); name duplicate error; missing attributes or name error.

### 1.8 mj-font, mj-breakpoint, mj-style
- mj-font: {name, href} both required strings (null error), unknown keys ignored, duplicates error; attributes required; always emitted.
- mj-breakpoint: {width} required if attributes present (`{}` error); attributes omitted -> width ""; emitted iff non-empty. (serde-derived) may be a 1-element array.
- mj-style: {inline: Option<String>}; `{}` and `{"inline":null}` accepted (no attrs emitted); unknown keys ignored.

### 1.9 Untagged decoding model
serde untagged buffers the value into a Content tree (keeps duplicate keys), then tries each variant in order; first full success wins.
Per-component decode (`prelude/json.rs:216-253`): object only; keys type/attributes/children (after unescape, case-sensitive); other keys error; duplicate type/attributes/children error; type must be a string equal to the tag. attributes: `()` -> null or absent only (`{}` error); AttributeMap object of string/null; required for mj-font, mj-class, includes; others default. children: `()` -> null or absent only (`[]` error — this is why `children:[]` on mj-image forces Node fallback); Vec -> array only (null error); String -> string only; OneOrMany -> bare child or array. Any descendant failure fails the variant.

Body context (D24) MjBodyChild order (`mj_body/children.rs:28-49`): Comment, MjAccordion, MjButton, MjCarousel, MjColumn, MjDivider, MjGroup, MjHero, MjInclude, MjImage, MjNavbar, MjRaw, MjSection, MjSocial, MjSpacer, MjTable, MjText, MjWrapper, Node<MjBodyChild>, Text. Node accepts any type string, AttributeMap attributes, Vec<MjBodyChild> children (re-decoded, so typed descendants become typed). Node fails only if not object, no string type, unknown/duplicate keys, bad attributes, non-array children, or a child fails. String -> Text; number/bool/null/array child error.

Raw context (`mj_raw/children.rs`): ConditionalComment, Comment, Node<MjRawChild>, Text. All strings decode as ConditionalComment (same output as Text; one "raw string" kind is fine). Raw Node children are MjRawChild (no typed variants). Used by mj-text, mj-raw, mj-navbar-link, mj-social-element, mj-accordion-text.

Head context: Comment, MjAttributes, MjBreakpoint, MjFont, MjInclude, MjPreview, MjRaw, MjStyle, MjTitle. No Node, no Text: unknown types and strings error.

mj-preview: OneOrMany<{Comment, Text}>: One tried first, then Many. One serializes bare. Do not normalize.

### 1.10 serde_json compact string escaping (ser.rs:2079-2160)
`"`->`\"`, `\`->`\\`, 0x08 `\b`, 0x09 `\t`, 0x0A `\n`, 0x0C `\f`, 0x0D `\r`, other <0x20 -> `\u00xx` lowercase hex. Everything else raw (`/ < > & '`, DEL, U+2028/9, non-ASCII). Keys same. No whitespace/newline.

### 1.11 Decode-side syntax
Strict JSON; whitespace space/\t/\n/\r; exactly one value (trailing garbage error); empty error. Strings: raw control chars error; escapes `\" \\ \/ \b \f \n \r \t \uXXXX`; lone surrogate error; pairs combine. Invalid UTF-8 rejected. Numbers standard grammar; never valid AST values except inside ignored keys; in buffered contexts (below root) f64 overflow like 1e999 is an error.
Recursion limit (de.rs:1370-1385): remaining_depth starts 128; each `[`/`{` decrements; reaching 0 errors. Max 127 nested containers. Goldens: 123 ok (upstream/issues/depth-limit-legitimate-nesting), 128 fails. Applies during the single parse pass even inside ignored values.
Root decoded directly from stream: object only; type required; unknown keys error. Unknown keys inside root mjml attributes are skipped without validation (a lone surrogate or out-of-range number there is accepted; untested).

### 1.12 Reference algorithm
1. Parse JSON into an ordered tree (objects as []pair keeping duplicates), validate strings, depth counter.
2. Decode root with strict rules + MjmlAttributes rules.
3. Per context, ordered variant list; first full success wins.
4. Any failure -> ErrInvalidJSON.

## 2. Printer (`prelude/print.rs` + per-element print.rs)

### 2.1 Primitives (`prelude/print.rs:202-324`)
- Dense: indent/newline no-ops; no trailing newline. Pretty: 2 spaces per level; newline `\n`.
- open_tag `<name`; close_tag `>`; closed_tag ` />`; end_tag `</name>`.
- push_attribute: ` name="value"`; None -> ` name`; `"` -> `&quot;` only; empty -> `name=""`.

### 2.2 Generic element (`prelude/print.rs:147-172`)
```
indent; <tag; attrs;
if has_children: ">" NL; level+1; children; level-1; indent; </tag>
else: " />"
NL
```
`()` children always ` />`. Empty Vec -> ` />` (`<mj-text />`, `<mj-body />`). A Vec with one empty-string child counts as having children: dense `<mj-text css-class=""></mj-text>`, pretty has an indent-only line.

### 2.3 Generic Node (`node/print.rs:5-26`)
`<tag` + attrs (null bare). If children empty AND (tag starts with "mj" OR void element) -> ` />` + NL. Void list: area, base, br, col, embed, hr, img, input, link, meta, param, source, track, wbr (`prelude/mod.rs:65-84`). Otherwise `>` NL, level+1, children, level-1, indent, `</tag>`, NL. Empty `<span>` -> dense `<span></span>`, pretty `<span>\n  </span>`. Void with children: `<br>x</br>`.

### 2.4 Text, ConditionalComment, Comment
Indent + raw string (no escape, no trim) + NL. Comment: indent + `<!--` + text + `-->` + NL. Text with \n not re-indented.

### 2.5 Special printers
- mj-title: indent `<mj-title>` raw `</mj-title>` NL; empty never ` />`.
- mj-preview: indent `<mj-preview>`; Text children raw push_str; Comment children via Comment::print (writes current indent + `<!--c-->` + NL at mj-preview level); `</mj-preview>` NL. Golden mj-preview-with-comment pretty: `<mj-preview>Hello ` + 4 spaces + `<!-- c -->\n world</mj-preview>`.
- mj-style (B14): Dense `<mj-style>` + verbatim + `</mj-style>`, no indent/newline, inline never printed. Pretty: indent `<mj-style>` NL; level+1; for each line of content.split('\n'): indent + strings.TrimSpace(line) + NL; level-1; indent `</mj-style>` NL. Empty content -> `<mj-style>\n<indent+1>\n<indent></mj-style>\n`.
- mj-font: `name="" href=""` always both. mj-breakpoint: `width` always.
- mj-class: name then others (null bare). mj-element: tag = name (even empty), attrs, always ` />`.
- mj-accordion-element: title then text.
- mj-include: always ` />`, children never printed (D14). path always; body: `type="html"` if html; head: `type="html"` or `type="css"` then `css-inline="inline"` if inline. Body include fallen back to Node prints as Node.
- Others: generic.

### 2.6 mjml root (`mjml/print.rs`)
Attr order dir, lang, owa (each if Some). Children head then body. No children -> `<mjml />`. Pretty ends with `\n`.

### 2.7 Summary
Pretty: 2-space indent, newline after every element/text/comment; text on its own line untrimmed; output ends with `\n`. Dense: no trailing newline.

### 2.8 Example pretty
```
<mjml>
  <mj-body>
    <mj-section>
      <mj-column>
        <mj-text>
          x
        </mj-text>
      </mj-column>
    </mj-section>
  </mj-body>
</mjml>
```

## 3. Notes
- ConditionalComment and Text give identical JSON and print.
- JSON-decoded and parsed Nodes serialize identically.
- Most error-prone rules: key order; omission rules (mj-font/mj-class/includes always emit attributes; mj-element always name); leaf `children:[]` triggers fallback while `null` is accepted; `attributes:{}` on `()` element is an error; accordion-element decode; unknown keys errors on components but ignored inside mjml/mj-font/mj-breakpoint/mj-style/include attributes; mj-element duplicates allowed; 127 nesting max; printer rules above.
