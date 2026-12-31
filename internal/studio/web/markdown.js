// Markdown para Runeforge Studio, sin dependencias.
//
// Los documentos (PRD, arquitectura, fuentes) los escriben agentes y pueden
// traer texto de terceros, así que todo se escapa antes de dar formato: el
// HTML que trae el documento se muestra como texto, nunca se interpreta. Los
// enlaces solo aceptan http, https y mailto.
(function () {
  "use strict";

  function escape(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  function safeURL(url) {
    const u = url.trim();
    return /^(https?:\/\/|mailto:)/i.test(u) ? u : "";
  }

  // Marcadores internos para apartar el código y los enlaces mientras se da
  // formato. El texto de entrada se limpia de ellos antes de empezar.
  const CODE = "\u0000", LINK = "\u0001";
  const clean = (t) => String(t ?? "").replace(/[\u0000\u0001]/g, "");

  // inline da formato dentro de una línea: `código`, **negrita**, *cursiva*,
  // ~~tachado~~ y [enlaces](https://...). Recibe texto sin escapar.
  function inline(text) {
    return format(clean(text), []);
  }

  // format comparte codes con las etiquetas de los enlaces, que pueden traer
  // código ya apartado.
  function format(text, codes) {
    // El código se aparta primero para que nada adentro tome formato.
    let s = text.replace(/`([^`\n]+)`/g, (_, c) => {
      codes.push(c);
      return CODE + (codes.length - 1) + CODE;
    });
    const links = [];
    s = s.replace(/\[([^\]\n]+)\]\(([^)\s]+)\)/g, (m, label, url) => {
      const href = safeURL(url);
      if (!href) return m;
      links.push({ label, href });
      return LINK + (links.length - 1) + LINK;
    });
    s = escape(s)
      .replace(/\*\*([^*\n]+?)\*\*/g, "<strong>$1</strong>")
      .replace(/__([^_\n]+?)__/g, "<strong>$1</strong>")
      .replace(/(^|[^*\w])\*([^*\s][^*\n]*?)\*(?![*\w])/g, "$1<em>$2</em>")
      .replace(/(^|[^_\w])_([^_\s][^_\n]*?)_(?![_\w])/g, "$1<em>$2</em>")
      .replace(/~~([^~\n]+?)~~/g, "<del>$1</del>");
    s = s.replace(/\u0001(\d+)\u0001/g, (_, i) => {
      const l = links[+i];
      if (!l) return "";
      return `<a href="${escape(l.href)}" target="_blank" rel="noopener noreferrer">${format(l.label, codes)}</a>`;
    });
    return s.replace(/\u0000(\d+)\u0000/g, (_, i) => (codes[+i] === undefined ? "" : `<code>${escape(codes[+i])}</code>`));
  }

  const isTableSep = (l) => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l);
  // cells parte una fila de tabla por "|", sin contar los que van escapados
  // (\|) ni los que están dentro de `código`.
  function cells(l) {
    const row = l.trim().replace(/^\|/, "").replace(/(^|[^\\])\|$/, "$1");
    const out = [];
    let cur = "", code = false;
    for (let k = 0; k < row.length; k++) {
      const ch = row[k];
      if (ch === "\\" && row[k + 1] === "|") { cur += "|"; k++; continue; }
      if (ch === "`") code = !code;
      if (ch === "|" && !code) { out.push(cur.trim()); cur = ""; continue; }
      cur += ch;
    }
    out.push(cur.trim());
    return out;
  }
  const listItem = /^(\s*)([-*+]|\d+[.)])\s+(.*)$/;

  function renderList(lines) {
    // lines: [{indent, ordered, text}]; anida por sangría.
    let html = "";
    const stack = [];
    for (const it of lines) {
      const tag = it.ordered ? "ol" : "ul";
      // Se sube de nivel solo si el elemento queda a la altura del nivel de
      // arriba o más afuera; una sangría intermedia sigue en el nivel actual.
      while (stack.length > 1 && it.indent < stack[stack.length - 1].indent && it.indent <= stack[stack.length - 2].indent) {
        html += "</li></" + stack.pop().tag + ">";
      }
      const top = stack[stack.length - 1];
      if (!top || it.indent > top.indent) {
        stack.push({ indent: it.indent, tag });
        html += "<" + tag + ">";
      } else if (top.tag !== tag) {
        // Mismo nivel, otro tipo de lista: se cierra una y empieza la otra.
        html += "</li></" + top.tag + "><" + tag + ">";
        top.tag = tag;
      } else {
        html += "</li>";
      }
      let text = it.text;
      let box = "";
      const task = /^\[([ xX])\]\s+(.*)$/.exec(text);
      if (task) {
        box = `<span class="md-task${task[1] === " " ? "" : " done"}" aria-hidden="true"></span>`;
        text = task[2];
      }
      html += "<li" + (task ? ' class="md-task-item"' : "") + ">" + box + inline(text);
    }
    while (stack.length) html += "</li></" + stack.pop().tag + ">";
    return html;
  }

  // block convierte un documento completo en HTML.
  function block(src) {
    const lines = clean(src).replace(/\r\n?/g, "\n").split("\n");
    let html = "";
    let i = 0;
    while (i < lines.length) {
      const line = lines[i];
      if (!line.trim()) { i++; continue; }

      const fence = /^\s*(```|~~~)\s*([\w+-]*)/.exec(line);
      if (fence) {
        const body = [];
        i++;
        while (i < lines.length && !lines[i].trim().startsWith(fence[1])) body.push(lines[i++]);
        i++;
        html += `<pre class="md-code"${fence[2] ? ` data-lang="${escape(fence[2])}"` : ""}><code>${escape(body.join("\n"))}</code></pre>`;
        continue;
      }

      const h = /^(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
      if (h) {
        const n = h[1].length;
        html += `<h${n}>${inline(h[2])}</h${n}>`;
        i++;
        continue;
      }

      if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) { html += "<hr>"; i++; continue; }

      if (/^\s*>/.test(line)) {
        const body = [];
        while (i < lines.length && /^\s*>/.test(lines[i])) body.push(lines[i++].replace(/^\s*>\s?/, ""));
        html += "<blockquote>" + block(body.join("\n")) + "</blockquote>";
        continue;
      }

      if (line.includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1])) {
        const head = cells(line);
        const align = cells(lines[i + 1]).map((c) => (c.startsWith(":") && c.endsWith(":") ? "center" : c.endsWith(":") ? "right" : ""));
        const style = (k) => (align[k] ? ` style="text-align:${align[k]}"` : "");
        i += 2;
        let t = "<div class=\"md-table\"><table><thead><tr>" + head.map((c, k) => `<th${style(k)}>${inline(c)}</th>`).join("") + "</tr></thead><tbody>";
        while (i < lines.length && lines[i].includes("|") && lines[i].trim()) {
          t += "<tr>" + cells(lines[i]).map((c, k) => `<td${style(k)}>${inline(c)}</td>`).join("") + "</tr>";
          i++;
        }
        html += t + "</tbody></table></div>";
        continue;
      }

      if (listItem.test(line)) {
        const items = [];
        while (i < lines.length) {
          const m = listItem.exec(lines[i]);
          if (m) {
            items.push({ indent: m[1].replace(/\t/g, "  ").length, ordered: /\d/.test(m[2]), text: m[3] });
            i++;
          } else if (lines[i].trim() && /^\s{2,}\S/.test(lines[i]) && items.length) {
            items[items.length - 1].text += " " + lines[i].trim(); // continuación del elemento
            i++;
          } else break;
        }
        html += renderList(items);
        continue;
      }

      const para = [];
      while (i < lines.length && lines[i].trim() && !/^\s*(#{1,6}\s|```|~~~|>)/.test(lines[i]) && !listItem.test(lines[i]) &&
        !(lines[i].includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1]))) {
        para.push(lines[i++].trim());
      }
      html += "<p>" + inline(para.join(" ")) + "</p>";
    }
    return html;
  }

  // Si algo falla al dar formato, se muestra el texto escapado: el panel no
  // se rompe y nunca cae a HTML sin escapar.
  const safe = (fn) => (t) => {
    try {
      return fn(t);
    } catch (e) {
      return escape(String(t ?? ""));
    }
  };

  window.RuneMarkdown = { block: safe(block), inline: safe(inline), escape };
})();
