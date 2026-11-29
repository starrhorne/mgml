//! goldengen: generates and checks the golden files of the mgml acceptance
//! corpus by running the real mrml on every case: mrml at the revision pinned
//! in fetch-mrml.sh plus the bug-fix patch series in patches/, fetched into
//! vendor/mrml by `make mrml-src` (Cargo.toml points there).
//!
//! Usage: goldengen [--root <cases dir>] [--only <case-id prefix>]... [--check] [--print-error]
//!
//! See acceptance/README.md ("Authoring cases" and "Regenerating goldens").

use std::borrow::Cow;
use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::fmt::Write as _;
use std::io::ErrorKind;
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::path::{Component, Path, PathBuf};
use std::process::ExitCode;

use mrml::mjml::Mjml;
use mrml::prelude::parser::loader::{IncludeLoader, IncludeLoaderError};
use mrml::prelude::parser::local_loader::LocalIncludeLoader;
use mrml::prelude::parser::memory_loader::MemoryIncludeLoader;
use mrml::prelude::parser::multi_loader::MultiIncludeLoader;
use mrml::prelude::parser::noop_loader::NoopIncludeLoader;
use mrml::prelude::parser::{Error as ParseError, Origin, ParserOptions, Span};
use mrml::prelude::print::Printable;
use mrml::prelude::render::{default_fonts, RenderOptions};
use serde::{Deserialize, Serialize};

const DEFAULT_ROOT: &str = "acceptance/testdata/cases";
const NO_MATCHING_LOADER_MSG: &str = "unable to find a compatible resolver";

// ---------------------------------------------------------------------------
// Manifest schema (mirrors acceptance/internal/corpus in Go; keep in sync)
// ---------------------------------------------------------------------------

#[derive(Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
struct Manifest {
    description: Option<String>,
    loader: Option<LoaderSpec>,
    renders: Option<Vec<RenderVariant>>,
    expect: Option<String>,
    error: Option<ErrorSpec>,
    compare: Option<CompareSpec>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct LoaderSpec {
    #[serde(rename = "type")]
    kind: String,
    files: Option<BTreeMap<String, String>>,
    files_from: Option<BTreeMap<String, String>>,
    root: Option<String>,
    routes: Option<Vec<RouteSpec>>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct RouteSpec {
    prefix: String,
    loader: LoaderSpec,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct RenderVariant {
    name: String,
    #[serde(default)]
    options: RenderOpts,
}

#[derive(Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
struct RenderOpts {
    disable_comments: Option<bool>,
    social_icon_origin: Option<String>,
    fonts: Option<BTreeMap<String, String>>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct ErrorSpec {
    kind: String,
    origin: Option<OriginOut>,
    span: Option<[usize; 2]>,
    span_unchecked: Option<String>,
    attribute: Option<String>,
    include_type: Option<String>,
    path: Option<String>,
    reason: Option<String>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct CompareSpec {
    mode: String,
    reason: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
struct OriginOut {
    include: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    path: Option<String>,
}

impl OriginOut {
    fn root() -> Self {
        Self {
            include: false,
            path: None,
        }
    }
    fn from_mrml(o: &Origin) -> Self {
        match o {
            Origin::Root => Self::root(),
            Origin::Include { path } => Self {
                include: true,
                path: Some(path.clone()),
            },
        }
    }
}

// ---------------------------------------------------------------------------
// Golden output schema
// ---------------------------------------------------------------------------

#[derive(Serialize)]
struct ParseGolden {
    title: Option<String>,
    preview: Option<String>,
    warnings: Vec<WarningOut>,
    roundtrip: Roundtrip,
}

#[derive(Serialize)]
struct WarningOut {
    kind: &'static str,
    origin: OriginOut,
    span: [usize; 2],
}

#[derive(Serialize)]
struct Roundtrip {
    json: bool,
    print_dense: bool,
}

/// golden/render_error.json of a render-error case (informational).
#[derive(Serialize)]
struct RenderErrorGolden {
    renders: Vec<RenderErrorOut>,
}

#[derive(Serialize)]
struct RenderErrorOut {
    name: String,
    message: String,
}

#[derive(Serialize, Clone)]
struct MrmlError {
    variant: &'static str,
    kind: String,
    origin: Option<OriginOut>,
    span: Option<[usize; 2]>,
    attribute: Option<String>,
    include_type: Option<String>,
    path: Option<String>,
    reason: Option<String>,
    message: String,
    source: Option<String>,
}

// ---------------------------------------------------------------------------
// Validation shared with the Go side
// ---------------------------------------------------------------------------

const KINDS_WITHOUT_SPAN: &[&str] = &[
    "unexpected-eof",
    "syntax",
    "no-root-element",
    "depth-limit",
    "size-limit",
];
const MJML_ERROR_KINDS: &[&str] = &[
    "unexpected-element",
    "unexpected-token",
    "missing-attribute",
    "invalid-attribute",
    "invalid-format",
    "unexpected-eof",
    "size-limit",
    "syntax",
    "no-root-element",
    "include-load",
    "unsupported-include",
    "depth-limit",
];

fn valid_segment(s: &str) -> bool {
    let b = s.as_bytes();
    !b.is_empty()
        && (b[0].is_ascii_lowercase() || b[0].is_ascii_digit())
        && b.iter().all(|c| {
            c.is_ascii_lowercase() || c.is_ascii_digit() || matches!(c, b'.' | b'_' | b'-')
        })
}

fn valid_render_name(s: &str) -> bool {
    !s.is_empty()
        && s.bytes()
            .all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'-')
}

/// A relative path that stays inside the case directory: non-empty, not
/// absolute, only normal components (no `..`, no `.`), forward slashes.
fn valid_rel_path(s: &str) -> bool {
    if s.is_empty() || s.contains('\\') || s.starts_with('/') {
        return false;
    }
    s.split('/')
        .all(|seg| !seg.is_empty() && seg != "." && seg != "..")
        && Path::new(s)
            .components()
            .all(|c| matches!(c, Component::Normal(_)))
}

fn validate_loader(spec: &LoaderSpec, at: &str, errs: &mut Vec<String>) {
    let forbid = |name: &str, present: bool, errs: &mut Vec<String>| {
        if present {
            errs.push(format!(
                "{at}: field {name:?} is not allowed for loader type {:?}",
                spec.kind
            ));
        }
    };
    match spec.kind.as_str() {
        "noop" => {
            forbid("files", spec.files.is_some(), errs);
            forbid("files_from", spec.files_from.is_some(), errs);
            forbid("root", spec.root.is_some(), errs);
            forbid("routes", spec.routes.is_some(), errs);
        }
        "memory" | "custom" => {
            forbid("root", spec.root.is_some(), errs);
            forbid("routes", spec.routes.is_some(), errs);
            if let (Some(f), Some(ff)) = (&spec.files, &spec.files_from) {
                for k in f.keys() {
                    if ff.contains_key(k) {
                        errs.push(format!(
                            "{at}: key {k:?} is in both \"files\" and \"files_from\""
                        ));
                    }
                }
            }
            if let Some(ff) = &spec.files_from {
                for (k, p) in ff {
                    if !valid_rel_path(p) {
                        errs.push(format!(
                            "{at}: files_from[{k:?}] = {p:?} must be a relative path inside the case directory"
                        ));
                    }
                }
            }
        }
        "local" => {
            forbid("files", spec.files.is_some(), errs);
            forbid("files_from", spec.files_from.is_some(), errs);
            forbid("routes", spec.routes.is_some(), errs);
            match &spec.root {
                None => errs.push(format!("{at}: loader type \"local\" requires \"root\"")),
                Some(r) if !valid_rel_path(r) => errs.push(format!(
                    "{at}: root {r:?} must be a relative path inside the case directory"
                )),
                _ => {}
            }
        }
        "multi" => {
            forbid("files", spec.files.is_some(), errs);
            forbid("files_from", spec.files_from.is_some(), errs);
            forbid("root", spec.root.is_some(), errs);
            match &spec.routes {
                None => errs.push(format!("{at}: loader type \"multi\" requires \"routes\"")),
                Some(routes) => {
                    for (i, r) in routes.iter().enumerate() {
                        validate_loader(&r.loader, &format!("{at}.routes[{i}].loader"), errs);
                    }
                }
            }
        }
        other => errs.push(format!(
            "{at}: unknown loader type {other:?} (want noop|memory|custom|local|multi)"
        )),
    }
}

fn validate_manifest(m: &Manifest, json_input: bool) -> Vec<String> {
    let mut errs = Vec::new();
    let expect = m.expect.as_deref().unwrap_or("ok");
    if expect != "ok" && expect != "error" && expect != "render-error" {
        errs.push(format!(
            "expect: {expect:?} (want \"ok\", \"error\" or \"render-error\")"
        ));
    }
    if let Some(l) = &m.loader {
        if json_input {
            errs.push("loader: not allowed for input.json cases".into());
        }
        validate_loader(l, "loader", &mut errs);
    }
    if let Some(d) = &m.description {
        if d.contains('\n') {
            errs.push("description: must be a single line".into());
        }
    }
    if expect == "error" {
        if m.renders.is_some() {
            errs.push("renders: not allowed when expect is \"error\"".into());
        }
        if m.compare.is_some() {
            errs.push("compare: not allowed when expect is \"error\"".into());
        }
        match &m.error {
            None => errs.push("error: required when expect is \"error\"".into()),
            Some(e) => validate_error_spec(e, json_input, &mut errs),
        }
    } else if m.error.is_some() {
        errs.push("error: only allowed when expect is \"error\"".into());
    }
    if expect == "render-error" && m.compare.is_some() {
        errs.push("compare: not allowed when expect is \"render-error\"".into());
    }
    if let Some(rs) = &m.renders {
        if rs.is_empty() {
            errs.push("renders: must not be empty (omit it for the default variant)".into());
        }
        let mut seen = BTreeSet::new();
        for (i, r) in rs.iter().enumerate() {
            if !valid_render_name(&r.name) {
                errs.push(format!(
                    "renders[{i}].name: {:?} must match [a-z0-9-]+",
                    r.name
                ));
            }
            if !seen.insert(r.name.clone()) {
                errs.push(format!("renders[{i}].name: duplicate {:?}", r.name));
            }
            if let Some(s) = &r.options.social_icon_origin {
                if s.is_empty() {
                    errs.push(format!(
                        "renders[{i}].options.social_icon_origin: must not be empty (omit it for the default)"
                    ));
                }
            }
        }
    }
    if let Some(c) = &m.compare {
        match c.mode.as_str() {
            "exact" => {
                if c.reason.is_some() {
                    errs.push("compare.reason: only allowed with mode \"structural\"".into());
                }
            }
            "structural" => {
                if c.reason.as_deref().map(str::trim).unwrap_or("").is_empty() {
                    errs.push(
                        "compare.reason: required (non-empty) for mode \"structural\"".into(),
                    );
                }
            }
            other => errs.push(format!(
                "compare.mode: {other:?} (want \"exact\" or \"structural\")"
            )),
        }
    }
    errs
}

fn validate_error_spec(e: &ErrorSpec, json_input: bool, errs: &mut Vec<String>) {
    if json_input {
        if e.kind != "invalid-json" {
            errs.push(format!(
                "error.kind: {:?}; input.json error cases must use \"invalid-json\"",
                e.kind
            ));
        }
        if e.origin.is_some()
            || e.span.is_some()
            || e.span_unchecked.is_some()
            || e.attribute.is_some()
            || e.include_type.is_some()
            || e.path.is_some()
            || e.reason.is_some()
        {
            errs.push(
                "error: input.json error cases allow only {\"kind\":\"invalid-json\"}".into(),
            );
        }
        return;
    }
    let k = e.kind.as_str();
    if !MJML_ERROR_KINDS.contains(&k) {
        errs.push(format!("error.kind: unknown kind {k:?}"));
    }
    match &e.origin {
        None => errs.push("error.origin: required".into()),
        Some(o) => {
            if o.include && o.path.as_deref().unwrap_or("").is_empty() {
                errs.push("error.origin.path: required when include is true".into());
            }
            if !o.include && o.path.is_some() {
                errs.push("error.origin.path: only allowed when include is true".into());
            }
            if k == "no-root-element" && o.include {
                errs.push("error.origin: no-root-element is always at the root".into());
            }
        }
    }
    if e.span.is_some() && e.span_unchecked.is_some() {
        errs.push("error: give either span or span_unchecked, not both".into());
    }
    if let Some(r) = &e.span_unchecked {
        if r.trim().is_empty() {
            errs.push("error.span_unchecked: must be a non-empty reason".into());
        }
    }
    if let Some([a, b]) = e.span {
        if a > b {
            errs.push(format!("error.span: start {a} > end {b}"));
        }
    }
    if KINDS_WITHOUT_SPAN.contains(&k) && (e.span.is_some() || e.span_unchecked.is_some()) {
        errs.push(format!(
            "error: kind {k:?} has no position; remove span/span_unchecked"
        ));
    }
    let only = |name: &str, present: bool, want: &str, errs: &mut Vec<String>| {
        if present && k != want {
            errs.push(format!("error.{name}: only allowed for kind {want:?}"));
        }
        if !present && k == want {
            errs.push(format!("error.{name}: required for kind {want:?}"));
        }
    };
    only(
        "attribute",
        e.attribute.is_some(),
        "missing-attribute",
        errs,
    );
    only(
        "include_type",
        e.include_type.is_some(),
        "unsupported-include",
        errs,
    );
    only("path", e.path.is_some(), "include-load", errs);
    only("reason", e.reason.is_some(), "include-load", errs);
    if let Some(t) = &e.include_type {
        if t != "html" && t != "css-inline" {
            errs.push(format!(
                "error.include_type: {t:?} (want \"html\" or \"css-inline\")"
            ));
        }
    }
    if let Some(r) = &e.reason {
        if !matches!(
            r.as_str(),
            "not-found" | "no-matching-loader" | "unreadable"
        ) {
            errs.push(format!(
                "error.reason: {r:?} (want not-found|no-matching-loader|unreadable)"
            ));
        }
    }
}

// ---------------------------------------------------------------------------
// mrml error -> contract mapping
// ---------------------------------------------------------------------------

fn span_arr(s: &Span) -> [usize; 2] {
    [s.start, s.end]
}

fn loader_reason(e: &IncludeLoaderError) -> &'static str {
    if e.message == Some(NO_MATCHING_LOADER_MSG) {
        "no-matching-loader"
    } else if e.reason == ErrorKind::NotFound {
        "not-found"
    } else {
        "unreadable"
    }
}

fn map_error(err: &ParseError) -> MrmlError {
    let mut out = MrmlError {
        variant: "",
        kind: String::new(),
        origin: None,
        span: None,
        attribute: None,
        include_type: None,
        path: None,
        reason: None,
        message: err.to_string(),
        source: std::error::Error::source(err).map(|s| s.to_string()),
    };
    let set = |out: &mut MrmlError, v: &'static str, k: &str, o: &Origin, s: Option<&Span>| {
        out.variant = v;
        out.kind = k.to_string();
        out.origin = Some(OriginOut::from_mrml(o));
        out.span = s.map(span_arr);
    };
    match err {
        ParseError::UnexpectedElement { origin, position } => set(
            &mut out,
            "UnexpectedElement",
            "unexpected-element",
            origin,
            Some(position),
        ),
        ParseError::UnexpectedToken { origin, position } => set(
            &mut out,
            "UnexpectedToken",
            "unexpected-token",
            origin,
            Some(position),
        ),
        ParseError::MissingAttribute {
            name,
            origin,
            position,
        } => {
            set(
                &mut out,
                "MissingAttribute",
                "missing-attribute",
                origin,
                Some(position),
            );
            out.attribute = Some(name.to_string());
        }
        ParseError::InvalidAttribute { origin, position } => set(
            &mut out,
            "InvalidAttribute",
            "invalid-attribute",
            origin,
            Some(position),
        ),
        ParseError::InvalidFormat { origin, position } => set(
            &mut out,
            "InvalidFormat",
            "invalid-format",
            origin,
            Some(position),
        ),
        ParseError::EndOfStream { origin } => {
            set(&mut out, "EndOfStream", "unexpected-eof", origin, None)
        }
        ParseError::SizeLimit { origin } => set(&mut out, "SizeLimit", "size-limit", origin, None),
        ParseError::ParserError { origin, .. } => {
            set(&mut out, "ParserError", "syntax", origin, None)
        }
        ParseError::NoRootNode => {
            out.variant = "NoRootNode";
            out.kind = "no-root-element".into();
        }
        ParseError::IncludeLoaderError {
            origin,
            position,
            source,
        } => {
            set(
                &mut out,
                "IncludeLoaderError",
                "include-load",
                origin,
                Some(position),
            );
            out.path = Some(source.path.clone());
            out.reason = Some(loader_reason(source).into());
        }
        ParseError::UnsupportedIncludeKind {
            kind,
            origin,
            position,
        } => {
            set(
                &mut out,
                "UnsupportedIncludeKind",
                "unsupported-include",
                origin,
                Some(position),
            );
            out.include_type = Some(match *kind {
                "css(inline)" => "css-inline".to_string(),
                other => other.to_string(),
            });
        }
        ParseError::DepthLimitExceeded { origin } => {
            set(&mut out, "DepthLimitExceeded", "depth-limit", origin, None)
        }
        #[allow(unreachable_patterns)]
        _ => {
            out.variant = "Unknown";
            out.kind = format!("unmapped mrml error variant: {err:?}");
        }
    }
    out
}

/// Compare the hand-authored manifest error with what mrml produced.
fn compare_error(spec: &ErrorSpec, got: &MrmlError) -> Vec<String> {
    let mut d = Vec::new();
    if spec.kind != got.kind {
        d.push(format!(
            "kind: manifest {:?}, mrml {:?} (variant {})",
            spec.kind, got.kind, got.variant
        ));
    }
    if got.kind == "invalid-json" {
        return d;
    }
    let want_origin = got.origin.clone().unwrap_or_else(OriginOut::root);
    if spec.origin.as_ref() != Some(&want_origin) {
        d.push(format!(
            "origin: manifest {}, mrml {}",
            json(&spec.origin),
            json(&want_origin)
        ));
    }
    match got.span {
        Some(s) => match (spec.span, &spec.span_unchecked) {
            (Some(ms), _) if ms != s => d.push(format!(
                "span: manifest [{}, {}], mrml [{}, {}]",
                ms[0], ms[1], s[0], s[1]
            )),
            (None, None) => d.push(format!(
                "span: mrml reports [{}, {}]; the manifest needs \"span\": [{}, {}] (or \"span_unchecked\": \"<reason>\")",
                s[0], s[1], s[0], s[1]
            )),
            _ => {}
        },
        None => {
            if spec.span.is_some() || spec.span_unchecked.is_some() {
                d.push(
                    "span: mrml reports no position; remove span/span_unchecked".to_string(),
                );
            }
        }
    }
    let field = |name: &str, m: &Option<String>, g: &Option<String>, d: &mut Vec<String>| {
        if g.is_some() && m != g {
            d.push(format!("{name}: manifest {}, mrml {}", json(m), json(g)));
        }
    };
    field("attribute", &spec.attribute, &got.attribute, &mut d);
    field(
        "include_type",
        &spec.include_type,
        &got.include_type,
        &mut d,
    );
    field("path", &spec.path, &got.path, &mut d);
    field("reason", &spec.reason, &got.reason, &mut d);
    d
}

/// The manifest `error` object that would match mrml's error.
fn suggested_error(got: &MrmlError) -> String {
    let mut m = serde_json::Map::new();
    m.insert("kind".into(), got.kind.clone().into());
    if got.kind != "invalid-json" {
        let o = got.origin.clone().unwrap_or_else(OriginOut::root);
        m.insert("origin".into(), serde_json::to_value(o).unwrap());
        if let Some(s) = got.span {
            m.insert("span".into(), serde_json::json!(s));
        }
        for (k, v) in [
            ("attribute", &got.attribute),
            ("include_type", &got.include_type),
            ("path", &got.path),
            ("reason", &got.reason),
        ] {
            if let Some(v) = v {
                m.insert(k.into(), v.clone().into());
            }
        }
    }
    format!(
        "{{\"expect\": \"error\", \"error\": {}}}",
        serde_json::Value::Object(m)
    )
}

fn describe_error(got: &MrmlError) -> String {
    let mut s = String::new();
    let _ = writeln!(s, "    mrml variant: {}", got.variant);
    let _ = writeln!(s, "    kind:         {}", got.kind);
    let _ = writeln!(s, "    origin:       {}", json(&got.origin));
    let _ = writeln!(s, "    span:         {}", json(&got.span));
    for (k, v) in [
        ("attribute", &got.attribute),
        ("include_type", &got.include_type),
        ("path", &got.path),
        ("reason", &got.reason),
    ] {
        if let Some(v) = v {
            let _ = writeln!(s, "    {k:<13} {v:?}", k = format!("{k}:"));
        }
    }
    let _ = writeln!(s, "    message:      {}", got.message);
    if let Some(src) = &got.source {
        let _ = writeln!(s, "    source:       {src}");
    }
    let _ = write!(s, "    suggested case.json: {}", suggested_error(got));
    s
}

fn json<T: Serialize>(v: &T) -> String {
    serde_json::to_string(v).unwrap()
}

// ---------------------------------------------------------------------------
// Loaders and render options
// ---------------------------------------------------------------------------

fn memory_files(spec: &LoaderSpec, case_dir: &Path) -> Result<Vec<(String, String)>, String> {
    let mut out = Vec::new();
    if let Some(f) = &spec.files {
        for (k, v) in f {
            out.push((k.clone(), v.clone()));
        }
    }
    if let Some(ff) = &spec.files_from {
        for (k, p) in ff {
            let content = std::fs::read_to_string(case_dir.join(p))
                .map_err(|e| format!("loader files_from[{k:?}]: reading {p:?}: {e}"))?;
            out.push((k.clone(), content));
        }
    }
    Ok(out)
}

fn build_loader(
    spec: Option<&LoaderSpec>,
    case_dir: &Path,
) -> Result<Box<dyn IncludeLoader>, String> {
    let Some(spec) = spec else {
        return Ok(Box::new(NoopIncludeLoader));
    };
    Ok(match spec.kind.as_str() {
        "noop" => Box::new(NoopIncludeLoader),
        "memory" | "custom" => Box::new(MemoryIncludeLoader::from(memory_files(spec, case_dir)?)),
        "local" => Box::new(LocalIncludeLoader::new(
            case_dir.join(spec.root.as_deref().unwrap_or_default()),
        )),
        "multi" => {
            let mut multi = MultiIncludeLoader::<Box<dyn IncludeLoader>>::new();
            for r in spec.routes.as_deref().unwrap_or_default() {
                let sub = build_loader(Some(&r.loader), case_dir)?;
                multi = if r.prefix.is_empty() {
                    multi.with_any(sub)
                } else {
                    multi.with_starts_with(r.prefix.clone(), sub)
                };
            }
            Box::new(multi)
        }
        other => return Err(format!("unknown loader type {other:?}")),
    })
}

fn render_options(o: &RenderOpts) -> RenderOptions {
    RenderOptions {
        disable_comments: o.disable_comments.unwrap_or(false),
        social_icon_origin: o.social_icon_origin.clone().map(Cow::Owned),
        fonts: match &o.fonts {
            None => default_fonts(),
            Some(m) => m
                .iter()
                .map(|(k, v)| (k.clone(), Cow::Owned(v.clone())))
                .collect::<HashMap<_, _>>(),
        },
    }
}

// ---------------------------------------------------------------------------
// Case processing
// ---------------------------------------------------------------------------

struct Case {
    id: String,
    dir: PathBuf,
}

#[derive(Default)]
struct Outcome {
    files: BTreeMap<String, Vec<u8>>,
    is_error: bool,
    is_render_error: bool,
    rt_json: bool,
    rt_dense: bool,
    error_report: Option<String>,
}

fn default_renders() -> Vec<RenderVariant> {
    vec![RenderVariant {
        name: "default".into(),
        options: RenderOpts::default(),
    }]
}

/// The outcome of every render variant: the HTML, or mrml's render error.
type RenderOutcomes = Vec<(String, Result<String, String>)>;

fn render_all(m: &Mjml, renders: &[RenderVariant]) -> RenderOutcomes {
    renders
        .iter()
        .map(|r| {
            (
                r.name.clone(),
                m.render(&render_options(&r.options))
                    .map_err(|e| e.to_string()),
            )
        })
        .collect()
}

fn process_case(case: &Case) -> Result<Outcome, String> {
    let dir = &case.dir;
    let has_mjml = dir.join("input.mjml").is_file();
    let has_json = dir.join("input.json").is_file();
    if has_mjml && has_json {
        return Err("case has both input.mjml and input.json".into());
    }
    let json_input = has_json;
    let input_path = dir.join(if json_input {
        "input.json"
    } else {
        "input.mjml"
    });
    let input = std::fs::read_to_string(&input_path).map_err(|e| {
        format!(
            "reading {}: {e}",
            input_path.file_name().unwrap().to_string_lossy()
        )
    })?;

    let manifest: Manifest = match std::fs::read(dir.join("case.json")) {
        Ok(bytes) => serde_json::from_slice(&bytes).map_err(|e| format!("case.json: {e}"))?,
        Err(e) if e.kind() == ErrorKind::NotFound => Manifest::default(),
        Err(e) => return Err(format!("reading case.json: {e}")),
    };
    let problems = validate_manifest(&manifest, json_input);
    if !problems.is_empty() {
        return Err(format!(
            "invalid case.json:\n    {}\n{}",
            problems.join("\n    "),
            mrml_hint(&manifest, json_input, &input, dir)
        ));
    }
    let expect_error = manifest.expect.as_deref() == Some("error");
    let expect_render_error = manifest.expect.as_deref() == Some("render-error");
    let renders = manifest.renders.unwrap_or_else(default_renders);

    // Parse.
    let (result, warnings) = if json_input {
        match serde_json::from_str::<Mjml>(&input) {
            Ok(m) => (Ok(m), Vec::new()),
            Err(e) => (
                Err(MrmlError {
                    variant: "serde_json",
                    kind: "invalid-json".into(),
                    origin: None,
                    span: None,
                    attribute: None,
                    include_type: None,
                    path: None,
                    reason: None,
                    message: e.to_string(),
                    source: None,
                }),
                Vec::new(),
            ),
        }
    } else {
        let opts = ParserOptions {
            include_loader: build_loader(manifest.loader.as_ref(), dir)?,
        };
        match mrml::parse_with_options(&input, &opts) {
            Ok(out) => (Ok(out.element), out.warnings),
            Err(e) => (Err(map_error(&e)), Vec::new()),
        }
    };

    let mut out = Outcome::default();
    match (result, expect_error) {
        (Err(got), false) => Err(format!(
            "mrml failed but the case expects ok:\n{}",
            describe_error(&got)
        )),
        (Ok(_), true) => Err("mrml succeeded but the case expects an error".into()),
        (Err(got), true) => {
            let spec = manifest.error.as_ref().unwrap();
            let diffs = compare_error(spec, &got);
            if !diffs.is_empty() {
                return Err(format!(
                    "manifest error does not match mrml:\n    - {}\n{}",
                    diffs.join("\n    - "),
                    describe_error(&got)
                ));
            }
            out.is_error = true;
            out.error_report = Some(describe_error(&got));
            out.files
                .insert("mrml_error.json".into(), pretty(&got).into_bytes());
            Ok(out)
        }
        (Ok(mjml), false) => {
            let htmls = render_all(&mjml, &renders);
            for (name, res) in &htmls {
                match (res, expect_render_error) {
                    (Err(e), false) => {
                        return Err(format!(
                            "mrml fails to render variant {name:?} ({e}) but the case expects ok; use \"expect\": \"render-error\" if that is the behaviour under test"
                        ))
                    }
                    (Ok(_), true) => {
                        return Err(format!(
                            "mrml renders variant {name:?} but the case expects render-error"
                        ))
                    }
                    _ => {}
                }
            }
            let ast = serde_json::to_string(&mjml).map_err(|e| format!("to JSON: {e}"))?;
            let dense = mjml
                .print_dense()
                .map_err(|e| format!("print_dense: {e}"))?;
            let pretty_print = mjml
                .print_pretty()
                .map_err(|e| format!("print_pretty: {e}"))?;

            out.rt_json = match serde_json::from_str::<Mjml>(&ast) {
                Ok(m2) => {
                    serde_json::to_string(&m2).ok().as_deref() == Some(ast.as_str())
                        && render_all(&m2, &renders) == htmls
                }
                Err(_) => false,
            };
            out.rt_dense = if json_input {
                match mrml::parse(&dense) {
                    Ok(o) => dense_roundtrip_ok(&o.element, &dense, &renders, &htmls),
                    Err(_) => false,
                }
            } else {
                let opts = ParserOptions {
                    include_loader: build_loader(manifest.loader.as_ref(), dir)?,
                };
                match mrml::parse_with_options(&dense, &opts) {
                    Ok(o) => dense_roundtrip_ok(&o.element, &dense, &renders, &htmls),
                    Err(_) => false,
                }
            };

            let golden = ParseGolden {
                title: mjml.get_title(),
                preview: mjml.get_preview(),
                warnings: warnings
                    .iter()
                    .map(|w| WarningOut {
                        kind: w.kind.as_str(),
                        origin: OriginOut::from_mrml(&w.origin),
                        span: span_arr(&w.span),
                    })
                    .collect(),
                roundtrip: Roundtrip {
                    json: out.rt_json,
                    print_dense: out.rt_dense,
                },
            };
            out.files
                .insert("parse.json".into(), pretty(&golden).into_bytes());
            out.files.insert("ast.json".into(), ast.into_bytes());
            out.files
                .insert("print.dense.mjml".into(), dense.into_bytes());
            out.files
                .insert("print.pretty.mjml".into(), pretty_print.into_bytes());
            out.is_render_error = expect_render_error;
            if expect_render_error {
                let golden = RenderErrorGolden {
                    renders: htmls
                        .into_iter()
                        .map(|(name, res)| RenderErrorOut {
                            name,
                            message: res.err().unwrap_or_default(),
                        })
                        .collect(),
                };
                out.files
                    .insert("render_error.json".into(), pretty(&golden).into_bytes());
            } else {
                for (name, res) in htmls {
                    out.files.insert(
                        format!("render.{name}.html"),
                        res.unwrap_or_default().into_bytes(),
                    );
                }
            }
            Ok(out)
        }
    }
}

/// What mrml does with the input, to help fix an invalid manifest.
fn mrml_hint(manifest: &Manifest, json_input: bool, input: &str, dir: &Path) -> String {
    if json_input {
        return match serde_json::from_str::<Mjml>(input) {
            Ok(_) => "  mrml result: parses successfully".to_string(),
            Err(e) => format!(
                "  mrml result: invalid JSON: {e}\n    suggested case.json: {{\"expect\": \"error\", \"error\": {{\"kind\":\"invalid-json\"}}}}"
            ),
        };
    }
    let opts = match build_loader(manifest.loader.as_ref(), dir) {
        Ok(l) => ParserOptions { include_loader: l },
        Err(e) => return format!("  (mrml not run: {e})"),
    };
    match mrml::parse_with_options(input, &opts) {
        Ok(_) => "  mrml result: parses successfully".to_string(),
        Err(e) => format!("  mrml result:\n{}", describe_error(&map_error(&e))),
    }
}

fn dense_roundtrip_ok(
    m: &Mjml,
    dense: &str,
    renders: &[RenderVariant],
    htmls: &RenderOutcomes,
) -> bool {
    m.print_dense().ok().as_deref() == Some(dense) && &render_all(m, renders) == htmls
}

fn pretty<T: Serialize>(v: &T) -> String {
    let mut s = serde_json::to_string_pretty(v).unwrap();
    s.push('\n');
    s
}

// ---------------------------------------------------------------------------
// Discovery
// ---------------------------------------------------------------------------

fn discover(root: &Path, rel: &str, out: &mut Vec<Case>, problems: &mut Vec<String>) {
    let dir = if rel.is_empty() {
        root.to_path_buf()
    } else {
        root.join(rel)
    };
    if !rel.is_empty() && (dir.join("input.mjml").is_file() || dir.join("input.json").is_file()) {
        out.push(Case {
            id: rel.to_string(),
            dir,
        });
        return;
    }
    let mut entries: Vec<_> = match std::fs::read_dir(&dir) {
        Ok(rd) => rd.filter_map(Result::ok).collect(),
        Err(e) => {
            problems.push(format!("{}: {e}", dir.display()));
            return;
        }
    };
    entries.sort_by_key(|e| e.file_name());
    for e in entries {
        if !e.file_type().map(|t| t.is_dir()).unwrap_or(false) {
            continue;
        }
        let name = e.file_name().to_string_lossy().into_owned();
        let child = if rel.is_empty() {
            name.clone()
        } else {
            format!("{rel}/{name}")
        };
        if !valid_segment(&name) {
            problems.push(format!(
                "{child}: invalid path segment {name:?} (want [a-z0-9][a-z0-9._-]*)"
            ));
            continue;
        }
        discover(root, &child, out, problems);
    }
}

// ---------------------------------------------------------------------------
// main
// ---------------------------------------------------------------------------

struct Args {
    root: PathBuf,
    only: Vec<String>,
    check: bool,
    print_error: bool,
}

const USAGE: &str =
    "usage: goldengen [--root <cases dir>] [--only <case-id prefix>]... [--check] [--print-error]

  --root DIR      corpus root (default acceptance/testdata/cases, relative to the cwd)
  --only PREFIX   only cases whose id starts with PREFIX (repeatable), e.g. --only sample/
  --check         write nothing; report missing, stale and extra golden files (exit 1 if any)
  --print-error   also print mrml's error details and the matching case.json snippet for
                  every selected error case (useful when authoring error manifests)";

fn parse_args() -> Result<Args, String> {
    let mut a = Args {
        root: PathBuf::from(DEFAULT_ROOT),
        only: Vec::new(),
        check: false,
        print_error: false,
    };
    let mut it = std::env::args().skip(1);
    while let Some(arg) = it.next() {
        match arg.as_str() {
            "--root" => a.root = PathBuf::from(it.next().ok_or("--root needs a value")?),
            "--only" => a.only.push(it.next().ok_or("--only needs a value")?),
            "--check" => a.check = true,
            "--print-error" => a.print_error = true,
            "-h" | "--help" => {
                println!("{USAGE}");
                std::process::exit(0);
            }
            other => return Err(format!("unknown argument {other:?}")),
        }
    }
    Ok(a)
}

fn main() -> ExitCode {
    let args = match parse_args() {
        Ok(a) => a,
        Err(e) => {
            eprintln!("goldengen: {e}\n{USAGE}");
            return ExitCode::from(2);
        }
    };
    let root = match std::path::absolute(&args.root) {
        Ok(r) if r.is_dir() => r,
        _ => {
            eprintln!(
                "goldengen: corpus root {} is not a directory (run from the repo root or pass --root)",
                args.root.display()
            );
            return ExitCode::from(2);
        }
    };

    let mut cases = Vec::new();
    let mut failures: Vec<String> = Vec::new();
    discover(&root, "", &mut cases, &mut failures);
    if !args.only.is_empty() {
        cases.retain(|c| args.only.iter().any(|p| c.id.starts_with(p.as_str())));
        if cases.is_empty() {
            eprintln!("goldengen: no case matches --only {:?}", args.only);
            return ExitCode::FAILURE;
        }
    }

    let (mut n_ok, mut n_err, mut n_drift) = (0usize, 0usize, 0usize);
    let mut n_render_err = 0usize;
    let mut rt_json_false = Vec::new();
    let mut rt_dense_false = Vec::new();

    for case in &cases {
        let res = catch_unwind(AssertUnwindSafe(|| process_case(case))).unwrap_or_else(|p| {
            let msg = p
                .downcast_ref::<String>()
                .cloned()
                .or_else(|| p.downcast_ref::<&str>().map(|s| s.to_string()))
                .unwrap_or_else(|| "unknown panic".into());
            Err(format!("panic: {msg}"))
        });
        let outcome = match res {
            Ok(o) => o,
            Err(e) => {
                println!("FAIL {}: {e}", case.id);
                failures.push(case.id.clone());
                continue;
            }
        };
        if outcome.is_error {
            n_err += 1;
            if args.print_error {
                println!(
                    "error case {}:\n{}",
                    case.id,
                    outcome.error_report.as_deref().unwrap_or("")
                );
            }
        } else {
            if outcome.is_render_error {
                n_render_err += 1;
            } else {
                n_ok += 1;
            }
            if !outcome.rt_json {
                rt_json_false.push(case.id.clone());
            }
            if !outcome.rt_dense {
                rt_dense_false.push(case.id.clone());
            }
        }
        match sync_golden(case, &outcome.files, args.check) {
            Ok(n) => n_drift += n,
            Err(e) => {
                println!("FAIL {}: {e}", case.id);
                failures.push(case.id.clone());
            }
        }
    }

    println!(
        "goldengen: {} cases ({} ok, {} error, {} render-error), {} failures, {} golden files {}",
        cases.len(),
        n_ok,
        n_err,
        n_render_err,
        failures.len(),
        n_drift,
        if args.check { "out of date" } else { "updated" }
    );
    println!(
        "roundtrip.json=false: {}{}",
        rt_json_false.len(),
        list_suffix(&rt_json_false)
    );
    println!(
        "roundtrip.print_dense=false: {}{}",
        rt_dense_false.len(),
        list_suffix(&rt_dense_false)
    );
    if !failures.is_empty() {
        println!("failures:{}", list_suffix(&failures));
    }
    if !failures.is_empty() || (args.check && n_drift > 0) {
        ExitCode::FAILURE
    } else {
        ExitCode::SUCCESS
    }
}

fn list_suffix(ids: &[String]) -> String {
    ids.iter().map(|id| format!("\n  {id}")).collect()
}

/// Writes (or, in check mode, compares) the golden directory of a case.
/// Returns the number of files that were (or would be) changed.
fn sync_golden(
    case: &Case,
    files: &BTreeMap<String, Vec<u8>>,
    check: bool,
) -> Result<usize, String> {
    let gdir = case.dir.join("golden");
    let rel = |name: &str| format!("{}/golden/{name}", case.id);
    let mut changed = 0;
    let mut existing: BTreeMap<String, bool> = BTreeMap::new();
    match std::fs::read_dir(&gdir) {
        Ok(rd) => {
            for e in rd.filter_map(Result::ok) {
                let is_dir = e.file_type().map(|t| t.is_dir()).unwrap_or(false);
                existing.insert(e.file_name().to_string_lossy().into_owned(), is_dir);
            }
        }
        Err(e) if e.kind() == ErrorKind::NotFound => {}
        Err(e) => return Err(format!("reading golden dir: {e}")),
    }
    if !check && !files.is_empty() {
        std::fs::create_dir_all(&gdir).map_err(|e| format!("creating golden dir: {e}"))?;
    }
    for (name, bytes) in files {
        let path = gdir.join(name);
        let current = if existing.get(name) == Some(&false) {
            std::fs::read(&path).ok()
        } else {
            None
        };
        if current.as_deref() == Some(bytes.as_slice()) {
            continue;
        }
        changed += 1;
        if check {
            let what = if current.is_some() {
                "stale"
            } else {
                "missing"
            };
            println!("{what} {}", rel(name));
        } else {
            if existing.get(name) == Some(&true) {
                std::fs::remove_dir_all(&path).map_err(|e| format!("removing {name}: {e}"))?;
            }
            std::fs::write(&path, bytes).map_err(|e| format!("writing {name}: {e}"))?;
            println!("updated {}", rel(name));
        }
    }
    for (name, is_dir) in &existing {
        if files.contains_key(name) {
            continue;
        }
        changed += 1;
        if check {
            println!("extra {}", rel(name));
        } else {
            let r = if *is_dir {
                std::fs::remove_dir_all(gdir.join(name))
            } else {
                std::fs::remove_file(gdir.join(name))
            };
            r.map_err(|e| format!("removing {name}: {e}"))?;
            println!("removed {}", rel(name));
        }
    }
    Ok(changed)
}
