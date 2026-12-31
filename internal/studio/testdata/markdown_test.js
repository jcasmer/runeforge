// Casos del renderizador de Markdown del panel (web/markdown.js). Los corre
// TestMarkdownRenderer con node; se pueden correr a mano:
//   node internal/studio/testdata/markdown_test.js internal/studio/web/markdown.js
"use strict";
global.window = {};
require(require("path").resolve(process.argv[2]));
const { block, inline } = window.RuneMarkdown;
const cases = [
  ["# Título **x**", "<h1>Título <strong>x</strong></h1>"],
  ["texto `<b>` y **neg**", "<p>texto <code>&lt;b&gt;</code> y <strong>neg</strong></p>"],
  ["<script>alert(1)</script>", "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>"],
  ["[x](javascript:alert(1))", "<p>[x](javascript:alert(1))</p>"],
  ['[x](https://a.b/"onmouseover=1)', '<p><a href="https://a.b/&quot;onmouseover=1" target="_blank" rel="noopener noreferrer">x</a></p>'],
  ["- a\n- b\n  - c\n- d", "<ul><li>a</li><li>b<ul><li>c</li></ul></li><li>d</li></ul>"],
  ["1. uno\n2. dos", "<ol><li>uno</li><li>dos</li></ol>"],
  ["| a | b |\n|---|--:|\n| 1 | 2 |", '<div class="md-table"><table><thead><tr><th>a</th><th style="text-align:right">b</th></tr></thead><tbody><tr><td>1</td><td style="text-align:right">2</td></tr></tbody></table></div>'],
  ["```go\nif a < b {}\n```", '<pre class="md-code" data-lang="go"><code>if a &lt; b {}</code></pre>'],
  ["> cita\n> dos", "<blockquote><p>cita dos</p></blockquote>"],
  ["línea uno\nlínea dos\n\notro", "<p>línea uno línea dos</p><p>otro</p>"],
  ["---", "<hr>"],
  ["- [x] hecho\n- [ ] no", '<ul><li class="md-task-item"><span class="md-task done" aria-hidden="true"></span>hecho</li><li class="md-task-item"><span class="md-task" aria-hidden="true"></span>no</li></ul>'],
  ["snake_case_name y *énfasis*", "<p>snake_case_name y <em>énfasis</em></p>"],
  ["`**no**`", "<p><code>**no**</code></p>"],
  // Una etiqueta de enlace con código usa los mismos espacios de código.
  ["[`foo`](https://a.com)", '<p><a href="https://a.com" target="_blank" rel="noopener noreferrer"><code>foo</code></a></p>'],
  // Los marcadores internos que traiga el documento se descartan.
  ["x \u00000\u0000 y \u00011\u0001", "<p>x 0 y 1</p>"],
  ["> [**a**](mailto:a@b.c) `<i>`", '<blockquote><p><a href="mailto:a@b.c" target="_blank" rel="noopener noreferrer"><strong>a</strong></a> <code>&lt;i&gt;</code></p></blockquote>'],
  // Un | dentro de código o escapado no parte la celda.
  ["| op | uso |\n|---|---|\n| `a|b` | x \\| y |", '<div class="md-table"><table><thead><tr><th>op</th><th>uso</th></tr></thead><tbody><tr><td><code>a|b</code></td><td>x | y</td></tr></tbody></table></div>'],
  // Una sangría intermedia sigue en el nivel de adentro.
  ["- a\n    - b\n  - c\n- d", "<ul><li>a<ul><li>b</li><li>c</li></ul></li><li>d</li></ul>"],
  // Sangría menor que la del primer elemento: sigue en el mismo nivel.
  ["  - a\n- b", "<ul><li>a</li><li>b</li></ul>"],
  // Mezclar - y 1. al mismo nivel cambia de tipo de lista.
  ["- a\n1. b\n2. c", "<ul><li>a</li></ul><ol><li>b</li><li>c</li></ol>"],
];
let fail = 0;
for (const [src, want] of cases) {
  let got;
  try { got = block(src); } catch (e) { fail++; console.log("EXCEPCIÓN", JSON.stringify(src), e.message); continue; }
  if (want === null) { if (typeof got !== "string" || /<script/i.test(got)) { fail++; console.log("FALLA", JSON.stringify(src), got); } continue; }
  if (got !== want) { fail++; console.log("FALLA", JSON.stringify(src), "\n  got ", got, "\n  want", want); } }
if (inline("`UNIQUE(x)` **R13**") !== "<code>UNIQUE(x)</code> <strong>R13</strong>") { fail++; console.log("inline", inline("`UNIQUE(x)` **R13**")); }
// Ninguna entrada hace fallar al renderizador ni deja pasar HTML.
const nasty = ["\u0000", "\u0001x\u0001", "[", "[a](", "`", "**", "| |", "```", "<img src=x onerror=alert(1)>", "[x](https://a.b)\u00000\u0000"];
for (const s of nasty) {
  for (const fn of [block, inline]) {
    let out;
    try { out = fn(s); } catch (e) { fail++; console.log("EXCEPCIÓN", JSON.stringify(s), e.message); continue; }
    if (/<img/i.test(out)) { fail++; console.log("HTML sin escapar", JSON.stringify(s), out); }
  }
}
console.log(fail ? fail + " fallas" : "ok " + cases.length);
process.exit(fail ? 1 : 0);
