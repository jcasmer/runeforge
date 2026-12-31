/* Runeforge Studio: panel local de rune ui. Solo lee: el estado llega de
 * /api/state y los cambios por Server-Sent Events en /api/events. */
(function () {
  "use strict";
  const { createApp, ref, computed, onMounted, onBeforeUnmount, watch } = Vue;

  const STAGES = {
    pendiente: { label: "Pendiente", hint: "Sin rama todavía" },
    en_curso: { label: "En curso", hint: "Con rama y trabajo en marcha" },
    en_revision: { label: "En revisión", hint: "PR abierto: CI y tech lead" },
    decision: { label: "Necesita decisión", hint: "Tope de intentos o etiqueta needs-decision" },
    lista: { label: "Lista", hint: "Pasó o el PR entró a main" },
  };

  const HOOKS = {
    "guard-bash": "Comando bloqueado",
    "guard-edit": "Edición bloqueada",
    gate: "Gate no dejó terminar",
    format: "Formato",
  };

  // Íconos de trazo, 16 px, sin fuente de íconos: van dentro del binario.
  const ICON = {
    board: '<path d="M4 5h4v14H4zM10 5h4v9h-4zM16 5h4v6h-4z"/>',
    chart: '<path d="M4 19V5M4 19h16M8 15v-4M12 15V8M16 15v-6"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
    moon: '<path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
    x: '<path d="M6 6l12 12M18 6 6 18"/>',
    check: '<path d="m5 12 5 5L20 7"/>',
    circle: '<circle cx="12" cy="12" r="8"/>',
    shield: '<path d="M12 3 5 6v6c0 4 3 7 7 9 4-2 7-5 7-9V6z"/>',
    bolt: '<path d="M13 3 5 14h6l-1 7 8-11h-6z"/>',
    alert: '<path d="M12 4 2.5 20h19zM12 10v4M12 17v.5"/>',
    branch: '<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="9" r="2"/><path d="M6 7v10M18 11c0 4-6 3-12 6"/>',
    pr: '<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="19" r="2"/><path d="M6 7v10M18 17V9a3 3 0 0 0-3-3h-4M13 4l-2 2 2 2"/>',
    ext: '<path d="M14 4h6v6M20 4l-9 9M18 14v5H5V6h5"/>',
    rune: '<path d="M8 3v18M8 7l8-4M8 12l8 5M16 3v4M16 17v4"/>',
  };
  const svg = (name, size = 16) =>
    `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICON[name]}</svg>`;

  const money = (v) => "US$ " + (v || 0).toFixed(2);
  const duration = (ms) => {
    if (!ms) return "–";
    const s = Math.round(ms / 1000);
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
    if (h) return `${h} h ${m} min`;
    if (m) return `${m} min ${r} s`;
    return `${r} s`;
  };
  const when = (iso) => {
    if (!iso) return "";
    const d = new Date(iso);
    return d.toLocaleString("es", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  };
  const ago = (iso, now) => {
    if (!iso) return "";
    const s = Math.max(0, Math.round((now - new Date(iso)) / 1000));
    if (s < 10) return "ahora";
    if (s < 60) return `hace ${s} s`;
    if (s < 3600) return `hace ${Math.floor(s / 60)} min`;
    return `hace ${Math.floor(s / 3600)} h`;
  };

  const App = {
    setup() {
      const state = ref(null);
      const error = ref("");
      const live = ref("connecting"); // connecting | on | off
      const view = ref("board");
      const query = ref("");
      const epic = ref("");
      const selectedId = ref("");
      const now = ref(Date.now());
      let source = null, clock = null, retry = null;

      const dark = ref(Quasar.Dark.isActive);
      const toggleTheme = () => {
        Quasar.Dark.set(!Quasar.Dark.isActive);
        dark.value = Quasar.Dark.isActive;
        try { localStorage.setItem("rune-theme", dark.value ? "dark" : "light"); } catch (e) { /* almacenamiento no disponible */ }
      };

      const connect = () => {
        if (source) source.close();
        live.value = "connecting";
        source = new EventSource("api/events");
        source.addEventListener("estado", (ev) => {
          state.value = JSON.parse(ev.data);
          error.value = "";
          live.value = "on";
        });
        source.addEventListener("error", (ev) => {
          if (ev.data) { error.value = JSON.parse(ev.data); return; }
          live.value = "off";
          source.close();
          clearTimeout(retry);
          retry = setTimeout(connect, 4000);
        });
      };

      onMounted(() => {
        connect();
        clock = setInterval(() => (now.value = Date.now()), 5000);
        window.addEventListener("keydown", onKey);
      });
      onBeforeUnmount(() => {
        if (source) source.close();
        clearInterval(clock);
        clearTimeout(retry);
        window.removeEventListener("keydown", onKey);
      });

      const onKey = (e) => {
        if (e.key === "Escape") selectedId.value = "";
        if (e.key === "/" && document.activeElement.tagName !== "INPUT") {
          e.preventDefault();
          const el = document.getElementById("buscar");
          if (el) el.focus();
        }
      };

      const stories = computed(() => {
        if (!state.value) return [];
        const q = query.value.trim().toLowerCase();
        return state.value.historias.filter((h) =>
          (!epic.value || h.epica === epic.value) &&
          (!q || h.id.toLowerCase().includes(q) || h.titulo.toLowerCase().includes(q)));
      });
      const columns = computed(() =>
        (state.value ? state.value.etapas : []).map((s) => ({
          stage: s, ...STAGES[s], items: stories.value.filter((h) => h.etapa === s),
        })));
      const selected = computed(() =>
        state.value ? state.value.historias.find((h) => h.id === selectedId.value) : null);
      watch(selected, (s) => { if (!s) selectedId.value = ""; });

      const epicTitle = (id) => {
        const e = state.value && state.value.epicas.find((x) => x.id === id);
        return e ? e.titulo : id;
      };
      const stageOf = (id) => {
        const h = state.value && state.value.historias.find((x) => x.id === id);
        return h ? h.etapa : "en_curso";
      };
      const blocks = (h) => Object.values(h.resumen.bloqueos || {}).reduce((a, b) => a + b, 0);

      const totals = computed(() => {
        const r = state.value ? state.value.reporte : null;
        const t = r ? r.total : null;
        const all = state.value ? state.value.historias.length : 0;
        const blocked = t ? Object.values(t.bloqueos || {}).reduce((a, b) => a + b, 0) : 0;
        const firstTry = state.value ? state.value.historias.filter((h) => h.pasa && h.intentos === 1).length : 0;
        return {
          done: state.value ? state.value.historias.filter((h) => h.etapa === "lista").length : 0,
          all, firstTry,
          attempts: t ? t.intentos : 0,
          cost: t ? t.costo_usd : 0,
          time: t ? t.duracion_ms : 0,
          blocked,
        };
      });

      const maxCost = computed(() =>
        Math.max(0.0001, ...(state.value ? state.value.reporte.historias.map((r) => r.costo_usd) : [0])));

      const eventView = (e) => {
        switch (e.tipo) {
          case "intento":
            return e.pasa
              ? { icon: "check", tone: "ok", title: `Intento ${e.intento} pasó`, reason: "" }
              : { icon: "x", tone: "bad", title: `Intento ${e.intento} no pasó`, reason: "" };
          case "bloqueo":
            return { icon: "shield", tone: "bad", title: HOOKS[e.hook] || e.hook, reason: e.motivo };
          case "gate":
            return { icon: "alert", tone: "bad", title: HOOKS.gate, reason: e.motivo };
          case "corrida":
            return {
              icon: "bolt", tone: "run", title: "Corrida del agente",
              reason: [money(e.costo_usd), duration(e.duracion_ms), e.turnos ? `${e.turnos} turnos` : ""].filter(Boolean).join(", "),
            };
          default:
            return { icon: "circle", tone: "", title: e.tipo, reason: "" };
        }
      };

      const meter = (h) => [1, 2, 3].map((n) => (n <= h.intentos ? (h.pasa && n === h.intentos ? "ok" : "used") : ""));

      return {
        state, error, live, view, query, epic, selectedId, selected, now, dark,
        columns, totals, maxCost, toggleTheme, epicTitle, blocks, stageOf, eventView, meter,
        svg, money, duration, when, ago, STAGES,
      };
    },

    template: `
<div class="shell">
  <aside class="side">
    <div class="brand">
      <div class="brand-mark" v-html="svg('rune', 18)"></div>
      <div>
        <div class="brand-name">Runeforge</div>
        <div class="brand-sub">Studio</div>
      </div>
    </div>
    <nav class="nav" aria-label="Secciones">
      <button :aria-current="view === 'board' ? 'page' : null" @click="view = 'board'"><span v-html="svg('board')"></span>Tablero</button>
      <button :aria-current="view === 'metrics' ? 'page' : null" @click="view = 'metrics'"><span v-html="svg('chart')"></span>Métricas</button>
    </nav>
    <div class="side-foot">
      <div class="live" role="status">
        <span class="live-dot" :class="live"></span>
        <span v-if="live === 'on'">En vivo, actualizado {{ state ? ago(state.actualizado, now) : '' }}</span>
        <span v-else-if="live === 'connecting'">Conectando…</span>
        <span v-else>Sin conexión con rune ui</span>
      </div>
      <button class="btn ghost" @click="toggleTheme" :aria-label="dark ? 'Usar tema claro' : 'Usar tema oscuro'">
        <span v-html="svg(dark ? 'sun' : 'moon')"></span>{{ dark ? 'Tema claro' : 'Tema oscuro' }}
      </button>
    </div>
  </aside>

  <main class="main">
    <header class="top">
      <div>
        <h1>{{ view === 'board' ? 'Historias' : 'Métricas' }}</h1>
        <div class="where" v-if="state">
          <span>{{ state.proyecto }}</span>
          <span v-if="state.rama_actual" style="display:inline-flex;gap:6px;align-items:center"><span v-html="svg('branch', 14)"></span><span class="id">{{ state.rama_actual }}</span></span>
          <span v-if="!state.github">Sin gh: los PRs no se muestran</span>
        </div>
      </div>
    </header>

    <div class="content">
      <div v-if="error" class="notice" role="alert"><span v-html="svg('alert')"></span><span>{{ error }}</span></div>
      <div v-if="state && state.avisos.length" class="notice"><span v-html="svg('alert')"></span><ul><li v-for="a in state.avisos" :key="a">{{ a }}</li></ul></div>

      <section class="strip" v-if="state" aria-label="Resumen">
        <div class="stat"><div class="stat-label">Historias listas</div><div class="stat-value num">{{ totals.done }} <span class="stat-note">de {{ totals.all }}</span></div></div>
        <div class="stat"><div class="stat-label">Al primer intento</div><div class="stat-value num">{{ totals.firstTry }}</div></div>
        <div class="stat"><div class="stat-label">Intentos</div><div class="stat-value num">{{ totals.attempts }}</div></div>
        <div class="stat"><div class="stat-label">Bloqueos de hooks</div><div class="stat-value num">{{ totals.blocked }}</div></div>
        <div class="stat"><div class="stat-label">Costo de las corridas</div><div class="stat-value num">{{ money(totals.cost) }}</div><div class="stat-note num">{{ duration(totals.time) }}</div></div>
      </section>

      <template v-if="state && view === 'board'">
        <div v-if="!state.historias.length" class="empty">
          <h2>No hay historias todavía</h2>
          <p>Planea un requerimiento con <code>/rune:feature</code> y vuelve: el tablero se llena solo.</p>
        </div>
        <template v-else>
          <div class="toolbar">
            <label class="search"><span v-html="svg('search')"></span><input id="buscar" v-model="query" placeholder="Buscar por id o título  ( / )" aria-label="Buscar historias"></label>
            <select class="select" v-model="epic" aria-label="Filtrar por épica">
              <option value="">Todas las épicas</option>
              <option v-for="e in state.epicas" :key="e.id" :value="e.id">{{ e.id }}: {{ e.titulo }}</option>
            </select>
          </div>
          <div class="board">
            <section v-for="c in columns" :key="c.stage" class="col" :class="'s-' + c.stage" :aria-label="c.label">
              <div class="col-head" :title="c.hint"><span class="dot"></span><span class="col-title">{{ c.label }}</span><span class="col-count num">{{ c.items.length }}</span></div>
              <div class="col-body">
                <div v-if="!c.items.length" class="col-empty">{{ c.hint }}</div>
                <button v-for="h in c.items" :key="h.id" class="card" :class="'s-' + h.etapa" :aria-pressed="selectedId === h.id" @click="selectedId = h.id">
                  <div class="card-top"><span class="id">{{ h.id }}</span><span class="spacer" style="flex:1"></span><span v-if="h.resumen.costo_usd" class="num" style="font-size:12px">{{ money(h.resumen.costo_usd) }}</span></div>
                  <div class="card-title">{{ h.titulo }}</div>
                  <div class="card-foot">
                    <span class="meter" :class="{ full: h.intentos >= 3 && !h.pasa }" :aria-label="h.intentos + ' de 3 intentos'"><i v-for="(m, i) in meter(h)" :key="i" :class="m"></i></span>
                    <span class="num">{{ h.intentos }}/3</span>
                    <span class="spacer"></span>
                    <span v-if="blocks(h)" class="tag bad" title="Bloqueos de hooks"><span v-html="svg('shield', 12)"></span><span class="num">{{ blocks(h) }}</span></span>
                    <span v-if="h.pr" style="display:inline-flex;gap:4px;align-items:center" :title="'PR ' + h.pr.state"><span v-html="svg('pr', 13)"></span><span class="num">#{{ h.pr.number }}</span></span>
                  </div>
                </button>
              </div>
            </section>
          </div>
        </template>
      </template>

      <template v-if="state && view === 'metrics'">
        <div v-if="!state.reporte.historias.length" class="empty">
          <h2>Sin registros todavía</h2>
          <p>Cada intento, bloqueo y corrida queda en <code>.rune/runs/</code>. Corre <code>/rune:historia</code> para empezar.</p>
        </div>
        <div v-else class="table-wrap">
          <table class="data">
            <thead><tr><th>Historia</th><th>Estado</th><th class="r">Intentos</th><th class="r">Bloqueos</th><th class="r">Gate</th><th class="r">Corridas</th><th class="r">Turnos</th><th class="r">Duración</th><th class="r">Costo</th><th>Costo relativo</th></tr></thead>
            <tbody>
              <tr v-for="r in state.reporte.historias" :key="r.historia">
                <td><span class="id">{{ r.historia }}</span></td>
                <td><span class="pill" :class="'s-' + stageOf(r.historia)"><span class="dot"></span>{{ STAGES[stageOf(r.historia)].label }}</span></td>
                <td class="r num">{{ r.intentos }}</td>
                <td class="r num">{{ Object.values(r.bloqueos || {}).reduce((a, b) => a + b, 0) }}</td>
                <td class="r num">{{ r.gates }}</td>
                <td class="r num">{{ r.corridas }}</td>
                <td class="r num">{{ r.turnos }}</td>
                <td class="r num">{{ duration(r.duracion_ms) }}</td>
                <td class="r num">{{ money(r.costo_usd) }}</td>
                <td><div class="bar"><i :style="{ width: (100 * r.costo_usd / maxCost) + '%' }"></i></div></td>
              </tr>
            </tbody>
            <tfoot><tr><td>Total</td><td>{{ state.reporte.historias_pasadas === 1 ? '1 pasó' : state.reporte.historias_pasadas + ' pasaron' }}</td><td class="r num">{{ state.reporte.total.intentos }}</td><td class="r num">{{ totals.blocked }}</td><td class="r num">{{ state.reporte.total.gates }}</td><td class="r num">{{ state.reporte.total.corridas }}</td><td class="r num">{{ state.reporte.total.turnos }}</td><td class="r num">{{ duration(state.reporte.total.duracion_ms) }}</td><td class="r num">{{ money(state.reporte.total.costo_usd) }}</td><td></td></tr></tfoot>
          </table>
        </div>
      </template>

      <div v-if="!state && !error" class="empty"><h2>Cargando el estado del proyecto…</h2></div>
    </div>
  </main>

  <transition name="fade"><div v-if="selected" class="scrim" @click="selectedId = ''"></div></transition>
  <transition name="sheet">
    <aside v-if="selected" class="sheet" role="dialog" aria-modal="true" :aria-label="selected.id + ': ' + selected.titulo">
      <div class="sheet-head" :class="'s-' + selected.etapa">
        <div style="flex:1;min-width:0">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <span class="id">{{ selected.id }}</span>
            <span class="pill"><span class="dot"></span>{{ STAGES[selected.etapa].label }}</span>
          </div>
          <h2>{{ selected.titulo }}</h2>
          <div style="color:var(--muted);font-size:13px;margin-top:2px">{{ selected.epica }}: {{ epicTitle(selected.epica) }}</div>
        </div>
        <button class="btn icon ghost" @click="selectedId = ''" aria-label="Cerrar" v-html="svg('x')"></button>
      </div>
      <div class="sheet-body">
        <div class="section">
          <h3>Intentos</h3>
          <div style="display:flex;align-items:center;gap:12px">
            <span class="meter big" :class="{ full: selected.intentos >= 3 && !selected.pasa }"><i v-for="(m, i) in meter(selected)" :key="i" :class="m"></i></span>
            <span class="num" style="color:var(--muted)">{{ selected.intentos }} de 3{{ selected.pasa ? ', pasó' : '' }}</span>
          </div>
        </div>

        <div class="facts">
          <div class="fact"><b class="num">{{ selected.resumen.corridas }}</b><span>Corridas</span></div>
          <div class="fact"><b class="num">{{ blocks(selected) }}</b><span>Bloqueos</span></div>
          <div class="fact"><b class="num">{{ duration(selected.resumen.duracion_ms) }}</b><span>Duración</span></div>
          <div class="fact"><b class="num">{{ money(selected.resumen.costo_usd) }}</b><span>Costo</span></div>
        </div>

        <div class="section" v-if="selected.rama || selected.pr" style="display:flex;gap:8px;flex-wrap:wrap">
          <span v-if="selected.rama" class="tag"><span v-html="svg('branch', 12)"></span><span class="id">{{ selected.rama }}</span></span>
          <a v-if="selected.pr" class="btn" :href="selected.pr.url" target="_blank" rel="noopener noreferrer"><span v-html="svg('pr')"></span>PR #{{ selected.pr.number }}<span v-html="svg('ext', 14)"></span></a>
        </div>

        <div class="section">
          <h3>Criterios de aceptación</h3>
          <ul class="criteria" :class="{ done: selected.pasa }">
            <li v-for="c in selected.criterios" :key="c"><span v-html="svg(selected.pasa ? 'check' : 'circle', 14)"></span><span>{{ c }}</span></li>
          </ul>
        </div>

        <div class="section">
          <h3>Actividad</h3>
          <p v-if="!selected.eventos.length" style="color:var(--muted);margin:0">Sin actividad registrada todavía.</p>
          <ol v-else class="timeline">
            <li v-for="(e, i) in selected.eventos" :key="i" class="tl">
              <span class="tl-icon" :class="eventView(e).tone" v-html="svg(eventView(e).icon, 13)"></span>
              <div>
                <div class="tl-title">{{ eventView(e).title }}</div>
                <div class="tl-meta">{{ when(e.fecha) }}</div>
                <div v-if="eventView(e).reason" class="tl-reason">{{ eventView(e).reason }}</div>
              </div>
            </li>
          </ol>
        </div>
      </div>
    </aside>
  </transition>
</div>`,
  };

  let theme = null;
  try { theme = localStorage.getItem("rune-theme"); } catch (e) { /* almacenamiento no disponible */ }
  createApp(App)
    .use(Quasar, { config: { dark: theme === "dark" ? true : theme === "light" ? false : "auto" } })
    .mount("#app");
})();
