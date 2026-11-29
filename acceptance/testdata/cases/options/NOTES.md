# options/ notes (WP5)

## disable_comments
- Removes plain comments everywhere they render: body, containers, inside mj-text
  and mj-button content, body and head mj-raw, social/navbar children
  (`disable-comments/*`).
- Conditional comments (`<!--[if mso]>...<![endif]-->`, downlevel-revealed
  `<!--[if !mso]><!-->`) written in mj-raw are kept, and so are all the mso
  conditionals mrml generates itself (`disable-comments/conditional-comment`,
  `disable-comments/no-comments`).
- A plain comment nested inside a conditional comment in mj-raw is removed while
  the conditional is kept (`disable-comments/comment-inside-conditional`).
- Head comments are never rendered, with or without the option.

## social_icon_origin
- Plain string concatenation `origin + "<network>.png"`; no slash is added
  (`social-icon-origin/variants`, render `no-trailing-slash` gives
  `https://icons.example.com/socialfacebook.png`). `-noshare` variants use the base
  network icon. Relative origins are allowed.
- An explicit `src` (inline or via mj-attributes) is never touched by the origin.
- An unknown network name renders an `<img>` without any `src`
  (`social-icon-origin/unknown-network`).

## fonts
- The option map replaces the default map entirely: `{}` disables every import,
  including Ubuntu (`fonts/variants`, render `empty`).
- Only fonts that are used are imported, in first-use order (`fonts/unused-option-font`).
- mj-font beats the option map for the same name (`fonts/mj-font-beats-option`).
- Fonts used via mj-all and through interactive components (social, navbar,
  accordion) are resolved the same way (`fonts/via-mj-all`,
  `fonts/interactive-components`).
- Double-quoted names in a single-quoted attribute are matched after unquoting
  (`fonts/quoted-and-spaced-names`). That case also shows a printer quirk: the
  printer writes `"` as `&quot;` but the parser does not decode attribute values, so
  re-parsing the dense print yields different values: **`roundtrip.print_dense=false`**
  for `options/fonts/quoted-and-spaced-names`.

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). `fonts/quoted-and-spaced-names` now
renders the `"` as `&quot;` in the `style` attribute and round-trips through the
dense print (B3): the reparsed `&quot;` names match like `"` ones.
