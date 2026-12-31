/* Runeforge Studio: panel local de rune ui. Solo lee: el estado llega de
 * /api/state y los cambios por Server-Sent Events en /api/events. */
(function () {
  "use strict";
  const { createApp, ref, computed, onMounted, onBeforeUnmount, watch } = Vue;

  const STAGES = {
    pendiente: { label: "Pendiente", hint: "Sin rama todavía" },
    en_curso: { label: "En curso", hint: "Con rama y trabajo en marcha" },
    en_revision: { label: "En revisión", hint: "PR abierto: CI y tech lead" },
    decision: { label: "Necesita decisión", hint: "Tope de intentos, para replanear o needs-decision" },
    lista: { label: "Lista", hint: "Pasó, entró a main o se descartó" },
  };

  const DECISIONS = {
    "otro-intento": { label: "Dar un intento más", help: "Amplía el tope en un intento. Explica qué cambia para que esta vez funcione.", primary: true },
    replanear: { label: "Devolver al planificador", help: "El problema está en los criterios o en el alcance, no en el código. La historia sale del flujo hasta que la reactives." },
    descartar: { label: "Descartar", help: "La historia ya no hace falta. Sale del flujo y se cierra." },
    reactivar: { label: "Reactivar", help: "Vuelve al flujo con los intentos que le quedan.", primary: true },
  };

  const ROLES = {
    analista: "Analista",
    ba: "BA",
    arquitecto: "Arquitecto",
    planificador: "Planificador",
    qa: "QA",
    desarrollador: "Desarrollador",
    "tech-lead": "Tech lead",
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
    doc: '<path d="M7 3h7l5 5v13H7z"/><path d="M14 3v5h5M10 13h6M10 17h6"/>',
    pr: '<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="19" r="2"/><path d="M6 7v10M18 17V9a3 3 0 0 0-3-3h-4M13 4l-2 2 2 2"/>',
    ext: '<path d="M14 4h6v6M20 4l-9 9M18 14v5H5V6h5"/>',
    rune: '<path d="M8 3v18M8 7l8-4M8 12l8 5M16 3v4M16 17v4"/>',
    flag: '<path d="M5 21V4M5 4h11l-2 4 2 4H5"/>',
    undo: '<path d="M9 14 4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h8"/>',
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
      const feature = ref("*"); // filtro del tablero: * todos, "" la base, o un incremento
      const planView = ref(""); // planeación que se muestra: "" la base o un incremento
      const selectedId = ref("");
      const toast = ref(null);
      const busy = ref(false);
      const review = ref(null); // { etapa, titulo, texto, nota, error }
      const sources = ref(null); // { ruta, error, subiendo, arrastrando }
      const home = ref(null); // pantalla de inicio: { proyecto, recientes, selector, token }
      const homeForm = ref({ abrir: "", nuevo: "", crear: true, error: "" });
      const deciding = ref(null); // { id, decision, motivo, error }
      const restoring = ref(null); // { id, nombre, motivo, error }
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

      // Sin proyecto abierto, Studio arranca en la pantalla de inicio.
      const loadHome = async () => {
        try {
          const res = await fetch("api/inicio", { cache: "no-store" });
          if (res.ok) {
            home.value = await res.json();
            if (!home.value.proyecto) { live.value = "on"; return; }
          }
        } catch (e) { /* un servidor sin pantalla de inicio sirve un proyecto */ }
        connect();
      };
      const goHome = async () => {
        try { await post("api/inicio/cerrar", {}); window.location.reload(); }
        catch (e) { notify(e.message, "bad"); }
      };
      const homeAction = async (path, body, after) => {
        homeForm.value.error = "";
        busy.value = true;
        try {
          await post(path, body);
          if (after) after();
          window.location.reload();
        } catch (e) {
          homeForm.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };
      const openProject = (ruta) => homeAction("api/inicio/abrir", { ruta });
      const newProject = () => homeAction("api/inicio/nuevo", { ruta: homeForm.value.nuevo, crear: homeForm.value.crear },
        () => { try { sessionStorage.setItem("rune-fuentes", "1"); } catch (e) { /* sin almacenamiento */ } });
      const forgetProject = async (ruta) => {
        try { await post("api/inicio/olvidar", { ruta }); await loadHome(); }
        catch (e) { homeForm.value.error = e.message; }
      };
      const pickInto = async (field) => {
        try {
          const data = await post("api/inicio/elegir", { desde: homeForm.value[field] });
          if (data.ruta) homeForm.value[field] = data.ruta;
        } catch (e) { homeForm.value.error = e.message; }
      };
      // Recién creado un proyecto, el diálogo de fuentes se abre solo.
      watch(state, (v) => {
        let pending = false;
        try { pending = sessionStorage.getItem("rune-fuentes") === "1"; } catch (e) { /* sin almacenamiento */ }
        if (v && pending) {
          try { sessionStorage.removeItem("rune-fuentes"); } catch (e) { /* sin almacenamiento */ }
          openSources();
        }
      });

      onMounted(() => {
        loadHome();
        clock = setInterval(() => (now.value = Date.now()), 5000);
        window.addEventListener("keydown", onKey);
      });
      onBeforeUnmount(() => {
        if (source) source.close();
        clearInterval(clock);
        clearTimeout(retry);
        window.removeEventListener("keydown", onKey);
      });

      const notify = (text, tone = "ok") => {
        toast.value = { text, tone };
        clearTimeout(notify.t);
        notify.t = setTimeout(() => (toast.value = null), 4500);
      };

      // Las acciones van con el token de la sesión y como JSON: el servidor
      // rechaza cualquier otra cosa.
      const post = async (path, body) => {
        const res = await fetch(path, {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-Rune-Token": state.value ? state.value.token : (home.value ? home.value.token : "") },
          body: JSON.stringify(body),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.error || `Error ${res.status}`);
        return data;
      };

      const openReview = async (step) => {
        review.value = { etapa: step.id, titulo: step.id.includes("/") ? step.titulo + " de " + step.id.split("/")[1] : step.titulo, texto: "", nota: "", error: "", cargando: true, aprobacion: step.aprobacion, original: false, amplio: false };
        try {
          const res = await fetch(`api/doc?etapa=${encodeURIComponent(step.id)}`);
          review.value.texto = res.ok ? await res.text() : "";
          if (!res.ok) review.value.error = await res.text();
        } catch (e) {
          review.value.error = "No se pudo leer el documento.";
        }
        review.value.cargando = false;
      };
      const approve = async () => {
        busy.value = true;
        try {
          const data = await post("api/approve", { etapa: review.value.etapa, nota: review.value.nota });
          review.value = null;
          notify(data.mensaje + ". Haz commit para que quede en el repo.");
        } catch (e) {
          review.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };

      const ACCEPT = ".md,.txt,.csv,.tsv,.json,.yaml,.yml,.xml,.html,.pdf,.png,.jpg,.jpeg,.gif,.webp,.docx,.xlsx";
      const openSources = () => { sources.value = { ruta: "", error: "", subiendo: 0, arrastrando: false }; };
      const readBase64 = (file) => new Promise((resolve, reject) => {
        const r = new FileReader();
        r.onload = () => resolve(String(r.result).split(",")[1] || "");
        r.onerror = () => reject(new Error(`No se pudo leer ${file.name}`));
        r.readAsDataURL(file);
      });
      const uploadFiles = async (list) => {
        const files = Array.from(list || []);
        if (!files.length || !sources.value) return;
        sources.value.error = "";
        sources.value.arrastrando = false;
        const errors = [];
        let ok = 0;
        for (const f of files) {
          sources.value.subiendo++;
          try {
            await post("api/fuentes/subir", { nombre: f.name, contenido: await readBase64(f) });
            ok++;
          } catch (e) {
            errors.push(e.message);
          } finally {
            if (sources.value) sources.value.subiendo--;
          }
        }
        if (sources.value) sources.value.error = errors.join(" · ");
        await refresh();
        if (ok) notify(`${ok} archivo(s) en la bandeja. Prepara las fuentes antes de recolectar.`);
      };
      const sourcePath = async (accion, fuente) => {
        if (!fuente.trim()) { sources.value.error = "Escribe la ruta de un archivo o carpeta, o mcp:<conector>."; return; }
        busy.value = true;
        try {
          const data = await post("api/fuentes/ruta", { accion, fuente: fuente.trim() });
          if (accion === "agregar") sources.value.ruta = "";
          sources.value.error = "";
          await refresh();
          notify(data.mensaje);
        } catch (e) {
          sources.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };
      const prepareSources = async () => {
        busy.value = true;
        try {
          const data = await post("api/fuentes/preparar", {});
          sources.value.error = "";
          await refresh();
          notify(data.mensaje);
        } catch (e) {
          sources.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };
      // Las acciones sobre las fuentes cambian el estado al instante: no
      // espera al próximo aviso de /api/events.
      const refresh = async () => {
        try {
          const res = await fetch("api/state", { cache: "no-store" });
          if (res.ok) state.value = await res.json();
        } catch (e) { /* el próximo evento lo trae */ }
      };
      // Los pasos de la planeación que se muestran: la base o un incremento.
      const planSteps = computed(() => {
        if (!state.value) return [];
        if (!planView.value) return state.value.planeacion;
        const f = (state.value.incrementos || []).find((x) => x.id === planView.value);
        return f ? f.planeacion : state.value.planeacion;
      });
      // Si el incremento elegido desaparece, se vuelve a la base.
      Vue.watch(state, (st) => {
        if (st && planView.value && !(st.incrementos || []).some((x) => x.id === planView.value)) planView.value = "";
      });
      const epicsShown = computed(() => (state.value ? state.value.epicas : []).filter((e) => feature.value === "*" || (e.feature || "") === feature.value));
      const execute = async (body) => {
        busy.value = true;
        try {
          const data = await post("api/ejecutar", body);
          notify(data.mensaje);
        } catch (e) {
          notify(e.message, "bad");
        } finally {
          busy.value = false;
        }
      };
      const baseName = (p) => String(p).split(/[\\/]/).pop();

      const startDecision = (id, decision) => {
        deciding.value = { id, decision, motivo: "", error: "" };
        Vue.nextTick(() => { const el = document.getElementById("motivo"); if (el) el.focus(); });
      };
      const decide = async () => {
        if (!deciding.value.motivo.trim()) { deciding.value.error = "Escribe el motivo: queda en el registro de la historia."; return; }
        busy.value = true;
        try {
          const data = await post("api/decide", { id: deciding.value.id, decision: deciding.value.decision, motivo: deciding.value.motivo });
          deciding.value = null;
          notify(data.mensaje);
        } catch (e) {
          deciding.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };

      const startRestore = (id, nombre) => {
        restoring.value = { id, nombre, motivo: "", error: "" };
        Vue.nextTick(() => { const el = document.getElementById("motivo-cp"); if (el) el.focus(); });
      };
      const restore = async () => {
        if (!restoring.value.motivo.trim()) { restoring.value.error = "Escribe el motivo: queda en el registro de la historia."; return; }
        busy.value = true;
        try {
          const data = await post("api/restore", { id: restoring.value.id, nombre: restoring.value.nombre, motivo: restoring.value.motivo });
          restoring.value = null;
          notify(data.mensaje);
        } catch (e) {
          restoring.value.error = e.message;
        } finally {
          busy.value = false;
        }
      };
      const nextCommand = (h) => {
        if (h.pasa || h.estado || h.intentos >= h.tope) return "";
        return `/rune:historia ${h.id}`;
      };
      const copied = ref("");
      const copy = async (text) => {
        try { await navigator.clipboard.writeText(text); copied.value = text; setTimeout(() => (copied.value = ""), 2000); }
        catch (e) { notify("No se pudo copiar: selecciona el texto a mano.", "bad"); }
      };

      const onKey = (e) => {
        if (e.key === "Escape") {
          if (restoring.value) { restoring.value = null; return; }
          if (sources.value) { sources.value = null; return; }
          if (review.value) { review.value = null; return; }
          if (deciding.value) { deciding.value = null; return; }
          selectedId.value = "";
        }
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
          (feature.value === "*" || (h.feature || "") === feature.value) &&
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
        Math.max(0.0001, ...((state.value && state.value.reporte.historias) || []).map((r) => r.costo_usd)));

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
          case "decision":
            return { icon: "check", tone: "", title: `${e.por} decidió: ${(DECISIONS[e.decision] || { label: e.decision }).label.toLowerCase()}`, reason: e.motivo };
          case "checkpoint":
            return { icon: "flag", tone: "cp", title: `Checkpoint ${e.nombre}`, reason: e.commit.slice(0, 12), checkpoint: e.nombre };
          case "restauracion":
            return { icon: "undo", tone: "", title: `${e.por} volvió a ${e.nombre}`, reason: e.motivo };
          case "skills":
            return {
              icon: "doc", tone: "", title: `${ROLES[e.etapa] || e.etapa}: ${(e.skills || []).length ? "skills asignadas" : "sin skills asignadas"}`,
              reason: (e.skills || []).join(", "),
            };
          case "corrida":
            return {
              icon: "bolt", tone: "run", title: "Corrida del agente",
              reason: [money(e.costo_usd), duration(e.duracion_ms), e.turnos ? `${e.turnos} turnos` : ""].filter(Boolean).join(", "),
            };
          default:
            return { icon: "circle", tone: "", title: e.tipo, reason: "" };
        }
      };

      const meter = (h) => Array.from({ length: Math.max(h.tope || 3, h.intentos) }, (_, i) => i + 1)
        .map((n) => (n <= h.intentos ? (h.pasa && n === h.intentos ? "ok" : "used") : ""));
      const planDone = computed(() => planSteps.value.filter((p) => p.listo && (!p.aprobable || (p.aprobacion && p.aprobacion.estado === "aprobada"))).length);

      return {
        state, error, live, view, query, epic, selectedId, selected, now, dark,
        columns, totals, maxCost, toggleTheme, epicTitle, blocks, stageOf,
        toast, busy, review, md: RuneMarkdown.block, mdi: RuneMarkdown.inline, deciding, openReview, approve, startDecision, decide, planDone, DECISIONS, ROLES, planSteps, planView, feature, epicsShown, execute, home, homeForm, goHome, openProject, newProject, forgetProject, pickInto, sources, openSources, uploadFiles, sourcePath, prepareSources, baseName, ACCEPT,
        restoring, startRestore, restore, nextCommand, copy, copied, eventView, meter,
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
    <nav class="nav" aria-label="Secciones" v-if="!home || home.proyecto">
      <button :aria-current="view === 'board' ? 'page' : null" @click="view = 'board'"><span v-html="svg('board')"></span>Tablero</button>
      <button :aria-current="view === 'metrics' ? 'page' : null" @click="view = 'metrics'"><span v-html="svg('chart')"></span>Métricas</button>
      <button v-if="home" @click="goHome"><span v-html="svg('undo')"></span>Cambiar de proyecto</button>
    </nav>
    <div class="side-foot">
      <div class="live" role="status" v-if="!home || home.proyecto">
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

  <main v-if="home && !home.proyecto" class="main home">
    <header class="top"><div><h1>Proyectos</h1><div class="sub">Abre un proyecto de Runeforge o crea uno nuevo.</div></div></header>
    <div v-if="homeForm.error" class="field-error home-error" role="alert">{{ homeForm.error }}</div>
    <section class="home-grid">
      <div class="home-card">
        <h2>Recientes</h2>
        <ul v-if="home.recientes.length" class="recent-list">
          <li v-for="r in home.recientes" :key="r.ruta" :class="{ gone: !r.existe }">
            <button class="recent" :disabled="!r.existe || busy" @click="openProject(r.ruta)">
              <span class="recent-name">{{ r.nombre }}</span>
              <span class="recent-path mono">{{ r.ruta }}</span>
              <span class="plan-sub">{{ r.existe ? 'Abierto ' + ago(r.abierto, now) : 'Ya no tiene .rune' }}</span>
            </button>
            <button class="btn ghost small" @click="forgetProject(r.ruta)" :aria-label="'Quitar ' + r.nombre + ' de los recientes'">Quitar</button>
          </li>
        </ul>
        <p v-else class="plan-sub">Todavía no abriste ningún proyecto.</p>
      </div>
      <div class="home-card">
        <h2>Abrir proyecto</h2>
        <p class="plan-sub">Una carpeta que ya tiene <span class="mono">.rune</span>.</p>
        <form class="src-add" @submit.prevent="openProject(homeForm.abrir)">
          <input v-model="homeForm.abrir" class="field" aria-label="Carpeta del proyecto" placeholder="E:\\Proyectos\\facturacion">
          <button v-if="home.selector" type="button" class="btn" @click="pickInto('abrir')">Elegir…</button>
          <button type="submit" class="btn primary" :disabled="busy || !homeForm.abrir.trim()">Abrir</button>
        </form>
        <h2 class="home-gap">Nuevo proyecto</h2>
        <p class="plan-sub">Crea <span class="mono">.rune</span> en la carpeta y te lleva a las fuentes. Después, en Claude Code, la planeación corre con <span class="mono">/rune:feature</span>.</p>
        <form class="src-add" @submit.prevent="newProject">
          <input v-model="homeForm.nuevo" class="field" aria-label="Carpeta del proyecto nuevo" placeholder="E:\\Proyectos\\nuevo">
          <button v-if="home.selector" type="button" class="btn" @click="pickInto('nuevo')">Elegir…</button>
          <button type="submit" class="btn primary" :disabled="busy || !homeForm.nuevo.trim()">Crear</button>
        </form>
        <label class="check"><input type="checkbox" v-model="homeForm.crear"> Crear la carpeta si no existe</label>
      </div>
    </section>
  </main>

  <main v-else class="main">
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

      <section class="plan" v-if="state && view === 'board'" aria-label="Planeación">
        <div class="plan-head">
          <div><div class="plan-title">Planeación</div><div class="plan-sub">{{ planDone }} de {{ planSteps.length }} pasos completos. Las aprobaciones son tuyas: el agente no puede aprobar.</div></div>
          <button v-if="state.token" class="btn" @click="openSources"><span v-html="svg('doc', 15)"></span>Fuentes</button>
        </div>
        <div v-if="state.incrementos && state.incrementos.length" class="plan-tabs" role="tablist" aria-label="Requerimiento">
          <button role="tab" class="plan-tab" :aria-selected="planView === ''" @click="planView = ''">Base</button>
          <button v-for="f in state.incrementos" :key="f.id" role="tab" class="plan-tab" :aria-selected="planView === f.id" @click="planView = f.id">{{ f.id }}</button>
        </div>
        <ol class="steps">
          <li v-for="(p, i) in planSteps" :key="p.id" class="step" :class="{ done: p.listo && (!p.aprobable || (p.aprobacion && p.aprobacion.estado === 'aprobada')), wait: p.aprobable && p.listo && (!p.aprobacion || p.aprobacion.estado !== 'aprobada') }">
            <span class="step-n num">{{ i + 1 }}</span>
            <div class="step-text">
              <div class="step-title" v-html="mdi(p.titulo)"></div>
              <div class="step-meta">
                <template v-if="!p.listo && p.id.startsWith('arquitectura/')">Sin cambios: usa la base</template>
                <template v-else-if="!p.listo">Pendiente</template>
                <template v-else-if="!p.aprobable">Listo</template>
                <template v-else-if="p.aprobacion.estado === 'aprobada'">Aprobado por {{ p.aprobacion.por }}</template>
                <template v-else-if="p.aprobacion.estado === 'vencida'">Cambió después de aprobarlo</template>
                <template v-else>Espera tu aprobación</template>
              </div>
              <div class="step-skills" v-if="p.skills && p.skills.length" :aria-label="'Skills de ' + (ROLES[p.etapa] || p.etapa)">
                <span class="skill" v-for="sk in p.skills" :key="sk">{{ sk }}</span>
              </div>
            </div>
            <button v-if="p.aprobable && p.listo" class="btn" :class="{ primary: p.aprobacion.estado !== 'aprobada' }" @click="openReview(p)">
              <span v-html="svg('doc', 15)"></span>{{ p.aprobacion.estado === 'aprobada' ? 'Ver' : (p.aprobacion.estado === 'vencida' ? 'Revisar de nuevo' : 'Revisar y aprobar') }}
            </button>
          </li>
        </ol>
      </section>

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
            <select v-if="state.incrementos && state.incrementos.length" class="select" v-model="feature" aria-label="Filtrar por requerimiento" @change="epic = ''">
              <option value="*">Todos los requerimientos</option>
              <option value="">Base</option>
              <option v-for="f in state.incrementos" :key="f.id" :value="f.id">{{ f.id }}</option>
            </select>
            <select class="select" v-model="epic" aria-label="Filtrar por épica">
              <option value="">Todas las épicas</option>
              <option v-for="e in epicsShown" :key="e.id" :value="e.id">{{ e.id }}: {{ e.titulo }}</option>
            </select>
          </div>
          <div class="board">
            <section v-for="c in columns" :key="c.stage" class="col" :class="'s-' + c.stage" :aria-label="c.label">
              <div class="col-head" :title="c.hint"><span class="dot"></span><span class="col-title">{{ c.label }}</span><span class="col-count num">{{ c.items.length }}</span></div>
              <div class="col-body">
                <div v-if="!c.items.length" class="col-empty">{{ c.hint }}</div>
                <button v-for="h in c.items" :key="h.id" class="card" :class="'s-' + h.etapa" :aria-pressed="selectedId === h.id" @click="selectedId = h.id">
                  <div class="card-top"><span class="id">{{ h.id }}</span><span v-if="h.feature" class="tag">{{ h.feature }}</span><span class="spacer" style="flex:1"></span><span v-if="h.resumen.costo_usd" class="num" style="font-size:12px">{{ money(h.resumen.costo_usd) }}</span></div>
                  <div class="card-title" v-html="mdi(h.titulo)"></div>
                  <div v-if="h.estado" class="tag" :class="{ bad: h.estado === 'replanear' }">{{ h.estado === 'replanear' ? 'Para replanear' : 'Descartada' }}</div>
                  <div class="card-foot">
                    <span class="meter" :class="{ full: h.intentos >= h.tope && !h.pasa }" :aria-label="h.intentos + ' de ' + h.tope + ' intentos'"><i v-for="(m, i) in meter(h)" :key="i" :class="m"></i></span>
                    <span class="num">{{ h.intentos }}/{{ h.tope }}</span>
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
        <div v-if="!(state.reporte.historias || []).length" class="empty">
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
          <h2 v-html="mdi(selected.titulo)"></h2>
          <div style="color:var(--muted);font-size:13px;margin-top:2px">{{ selected.epica }}: {{ epicTitle(selected.epica) }}<template v-if="selected.feature"> · incremento {{ selected.feature }}</template></div>
        </div>
        <button class="btn icon ghost" @click="selectedId = ''" aria-label="Cerrar" v-html="svg('x')"></button>
      </div>
      <div class="sheet-body">
        <div class="section">
          <h3>Intentos</h3>
          <div style="display:flex;align-items:center;gap:12px">
            <span class="meter big" :class="{ full: selected.intentos >= selected.tope && !selected.pasa }"><i v-for="(m, i) in meter(selected)" :key="i" :class="m"></i></span>
            <span class="num" style="color:var(--muted)">{{ selected.intentos }} de {{ selected.tope }}{{ selected.tope > 3 ? ' (con ' + (selected.tope - 3) + ' autorizados)' : '' }}{{ selected.pasa ? ', pasó' : '' }}</span>
          </div>
        </div>

        <div class="section decision-box" v-if="selected.decisiones.length">
          <h3>Tu decisión</h3>
          <p class="decision-why" v-if="selected.estado === 'replanear'">La devolviste al planificador. Cuando los criterios estén corregidos, reactívala.</p>
          <p class="decision-why" v-else-if="selected.estado === 'descartada'">La descartaste. Puedes reactivarla si vuelve a hacer falta.</p>
          <p class="decision-why" v-else-if="selected.intentos >= selected.tope">Usó sus {{ selected.tope }} intentos sin pasar. El agente no sigue hasta que decidas.</p>
          <p class="decision-why" v-else>Puedes sacarla del flujo si el alcance cambió.</p>
          <div v-if="!deciding || deciding.id !== selected.id" class="decision-actions">
            <button v-for="d in selected.decisiones" :key="d" class="btn" :class="{ primary: DECISIONS[d].primary }" @click="startDecision(selected.id, d)">{{ DECISIONS[d].label }}</button>
          </div>
          <form v-else class="decision-form" @submit.prevent="decide">
            <div class="decision-name">{{ DECISIONS[deciding.decision].label }}</div>
            <p class="decision-help">{{ DECISIONS[deciding.decision].help }}</p>
            <label class="field-label" for="motivo">Motivo</label>
            <textarea id="motivo" v-model="deciding.motivo" rows="3" class="field" placeholder="Queda en el registro de la historia"></textarea>
            <div v-if="deciding.error" class="field-error" role="alert">{{ deciding.error }}</div>
            <div class="decision-actions">
              <button type="submit" class="btn primary" :disabled="busy">{{ DECISIONS[deciding.decision].label }}</button>
              <button type="button" class="btn ghost" @click="deciding = null">Cancelar</button>
            </div>
          </form>
        </div>

        <div class="facts">
          <div class="fact"><b class="num">{{ selected.resumen.corridas }}</b><span>Corridas</span></div>
          <div class="fact"><b class="num">{{ blocks(selected) }}</b><span>Bloqueos</span></div>
          <div class="fact"><b class="num">{{ duration(selected.resumen.duracion_ms) }}</b><span>Duración</span></div>
          <div class="fact"><b class="num">{{ money(selected.resumen.costo_usd) }}</b><span>Costo</span></div>
        </div>

        <div class="section" v-if="nextCommand(selected)">
          <h3>Cómo seguir</h3>
          <p class="decision-help" style="margin-bottom:8px">{{ selected.intentos ? 'Retoma donde quedó: si QA ya escribió las pruebas, empieza en la implementación.' : 'Arranca la historia en Claude Code.' }}</p>
          <div class="cmd"><code>{{ nextCommand(selected) }}</code><button class="btn icon ghost" @click="copy(nextCommand(selected))" :aria-label="'Copiar ' + nextCommand(selected)" v-html="svg(copied === nextCommand(selected) ? 'check' : 'copy', 15)"></button></div>
          <div v-if="state.ejecutar" class="run-actions">
            <button class="btn primary" :disabled="busy || !selected.plan_listo" @click="execute({ historia: selected.id })"><span v-html="svg('bolt', 15)"></span>Ejecutar en Claude Code</button>
            <button class="btn" :disabled="busy || !selected.plan_listo" @click="execute({ epica: selected.epica })">Ejecutar la épica {{ selected.epica }}</button>
          </div>
          <p v-if="state.ejecutar && !selected.plan_listo" class="decision-help">Para ejecutar: {{ selected.plan_falta }}.</p>
          <p v-else-if="state.ejecutar" class="decision-help">Se abre una terminal con Claude Code en el proyecto: ahí ves el trabajo y apruebas lo que pida.</p>
        </div>

        <div class="section" v-if="selected.rama || selected.pr" style="display:flex;gap:8px;flex-wrap:wrap">
          <span v-if="selected.rama" class="tag"><span v-html="svg('branch', 12)"></span><span class="id">{{ selected.rama }}</span></span>
          <a v-if="selected.pr" class="btn" :href="selected.pr.url" target="_blank" rel="noopener noreferrer"><span v-html="svg('pr')"></span>PR #{{ selected.pr.number }}<span v-html="svg('ext', 14)"></span></a>
        </div>

        <div class="section">
          <h3>Criterios de aceptación</h3>
          <ul class="criteria" :class="{ done: selected.pasa }">
            <li v-for="c in selected.criterios" :key="c"><span v-html="svg(selected.pasa ? 'check' : 'circle', 14)"></span><span v-html="mdi(c)"></span></li>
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
                <div v-if="eventView(e).reason" class="tl-reason" v-html="mdi(eventView(e).reason)"></div>
                <template v-if="eventView(e).checkpoint && state.token">
                  <button v-if="!restoring || restoring.nombre !== e.nombre || restoring.id !== selected.id" class="btn tl-btn" @click="startRestore(selected.id, e.nombre)"><span v-html="svg('undo', 14)"></span>Volver aquí</button>
                  <form v-else class="decision-form restore-form" @submit.prevent="restore">
                    <p class="decision-help">Deja los archivos como estaban en {{ e.nombre }} con un commit nuevo. El registro y los intentos usados se conservan.</p>
                    <label class="field-label" for="motivo-cp">Motivo</label>
                    <textarea id="motivo-cp" v-model="restoring.motivo" rows="2" class="field" placeholder="Por qué conviene volver a este punto"></textarea>
                    <div v-if="restoring.error" class="field-error" role="alert">{{ restoring.error }}</div>
                    <div class="decision-actions">
                      <button type="submit" class="btn primary" :disabled="busy">Volver a {{ e.nombre }}</button>
                      <button type="button" class="btn ghost" @click="restoring = null">Cancelar</button>
                    </div>
                  </form>
                </template>
              </div>
            </li>
          </ol>
        </div>
      </div>
    </aside>
  </transition>

  <transition name="fade"><div v-if="review" class="scrim top-scrim" @click="review = null"></div></transition>
  <transition name="fade">
    <div v-if="review" class="dialog doc-dialog" :class="{ amplio: review.amplio }" role="dialog" aria-modal="true" :aria-label="'Revisar ' + review.titulo">
      <div class="dialog-head">
        <div>
          <h2>{{ review.titulo }}</h2>
          <div class="plan-sub" v-if="review.aprobacion && review.aprobacion.estado === 'aprobada'">Aprobado por {{ review.aprobacion.por }} el {{ when(review.aprobacion.fecha) }}{{ review.aprobacion.nota ? ': ' + review.aprobacion.nota : '' }}</div>
          <div class="plan-sub" v-else-if="review.aprobacion && review.aprobacion.estado === 'vencida'">Lo aprobó {{ review.aprobacion.por }}, pero el documento cambió después. Revísalo de nuevo.</div>
          <div class="plan-sub" v-else>Léelo completo antes de aprobar: lo que apruebas es esta versión exacta.</div>
        </div>
        <div class="doc-tools">
          <button type="button" class="btn ghost small" :disabled="review.cargando" :aria-pressed="review.original" @click="review.original = !review.original">{{ review.original ? 'Ver con formato' : 'Ver texto original' }}</button>
          <button type="button" class="btn ghost small" :aria-pressed="review.amplio" @click="review.amplio = !review.amplio">{{ review.amplio ? 'Reducir' : 'Ampliar' }}</button>
          <button class="btn icon ghost" @click="review = null" aria-label="Cerrar" v-html="svg('x')"></button>
        </div>
      </div>
      <div class="dialog-body">
        <p v-if="review.cargando" class="plan-sub">Cargando…</p>
        <template v-else>
          <pre v-if="review.original" class="doc">{{ review.texto }}</pre>
          <article v-else class="doc-md" v-html="md(review.texto)"></article>
        </template>
      </div>
      <form v-if="!review.aprobacion || review.aprobacion.estado !== 'aprobada'" class="dialog-foot" @submit.prevent="approve">
        <label class="field-label" for="nota">Nota (opcional)</label>
        <input id="nota" v-model="review.nota" class="field" placeholder="Por ejemplo: alcance acotado a la fase 1">
        <div v-if="review.error" class="field-error" role="alert">{{ review.error }}</div>
        <div class="decision-actions">
          <button type="submit" class="btn primary" :disabled="busy || review.cargando || !review.texto">Aprobar {{ review.titulo }}</button>
          <button type="button" class="btn ghost" @click="review = null">Cancelar</button>
        </div>
      </form>
    </div>
  </transition>


  <transition name="fade"><div v-if="sources" class="scrim top-scrim" @click="sources = null"></div></transition>
  <transition name="fade">
    <div v-if="sources && state" class="dialog" role="dialog" aria-modal="true" aria-label="Fuentes de la recolección">
      <div class="dialog-head">
        <div>
          <h2>Fuentes</h2>
          <div class="plan-sub">Lo que el analista lee para armar el contexto y las épicas. Los archivos quedan en .rune/entrada, fuera de git; al repo solo entran los resúmenes que apruebes.</div>
        </div>
        <button class="btn icon ghost" @click="sources = null" aria-label="Cerrar" v-html="svg('x')"></button>
      </div>
      <div class="dialog-body sources">
        <div v-if="sources.error" class="field-error" role="alert">{{ sources.error }}</div>
        <section>
          <h3 class="src-title">Subir archivos</h3>
          <label class="dropzone" :class="{ over: sources.arrastrando }"
                 @dragover.prevent="sources.arrastrando = true" @dragleave.prevent="sources.arrastrando = false"
                 @drop.prevent="uploadFiles($event.dataTransfer.files)">
            <input type="file" multiple :accept="ACCEPT" class="visually-hidden" @change="uploadFiles($event.target.files); $event.target.value = ''">
            <span v-html="svg('doc', 20)"></span>
            <span><strong>Arrastra archivos aquí</strong> o haz clic para elegirlos</span>
            <span class="plan-sub">PDF, Word (.docx), Excel (.xlsx), imágenes y texto, hasta 30 MB. Audio todavía no.</span>
            <span v-if="sources.subiendo" class="plan-sub">Subiendo {{ sources.subiendo }}…</span>
          </label>
          <ul class="src-list" v-if="state.fuentes.bandeja.length">
            <li v-for="f in state.fuentes.bandeja" :key="f"><span class="mono">{{ f }}</span></li>
          </ul>
        </section>
        <section>
          <h3 class="src-title">Rutas y conectores</h3>
          <form class="src-add" @submit.prevent="sourcePath('agregar', sources.ruta)">
            <input v-model="sources.ruta" class="field" aria-label="Ruta o conector" placeholder="docs/, E:\\Proyectos\\especificaciones o mcp:google-drive">
            <button type="submit" class="btn" :disabled="busy">Agregar</button>
          </form>
          <ul class="src-list" v-if="state.fuentes.declaradas.length">
            <li v-for="d in state.fuentes.declaradas" :key="d">
              <span class="mono">{{ d }}</span>
              <button class="btn ghost small" :disabled="busy" @click="sourcePath('quitar', d)">Quitar</button>
            </li>
          </ul>
          <p v-else class="plan-sub">Ninguna todavía. Quedan en .rune/project.yaml, en la clave fuentes.</p>
        </section>
        <section>
          <div class="src-head">
            <h3 class="src-title">Preparación</h3>
            <button class="btn primary" :disabled="busy" @click="prepareSources">Preparar fuentes</button>
          </div>
          <p class="plan-sub">Convierte Word y Excel a texto y revisa que cada archivo se pueda leer. Después, /rune:feature hace la recolección y tú apruebas el corpus.</p>
          <ul class="src-list" v-if="state.fuentes.preparado">
            <li v-for="f in state.fuentes.preparado.archivos" :key="f.origen" :class="{ bad: f.estado === 'rechazada' }">
              <span v-html="svg(f.estado === 'rechazada' ? 'x' : 'check', 14)"></span>
              <span class="mono" :title="f.origen">{{ baseName(f.origen) }}</span>
              <span class="plan-sub">{{ f.estado === 'rechazada' ? f.motivo : (f.estado === 'convertida' ? 'convertido a texto' : f.tipo) }}</span>
            </li>
            <li v-for="u in state.fuentes.preparado.sin_confirmar || []" :key="'u-' + u" class="bad">
              <span v-html="svg('alert', 14)"></span><span class="mono">{{ u }}</span>
              <span class="plan-sub">está en project.yaml pero nadie la agregó: no se lee</span>
              <button class="btn ghost small" :disabled="busy" @click="sourcePath('agregar', u)">Confirmar</button>
            </li>
            <li v-for="c in state.fuentes.preparado.conectores || []" :key="c">
              <span v-html="svg('bolt', 14)"></span><span class="mono">{{ c }}</span><span class="plan-sub">lo lee el analista con el conector</span>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </transition>

  <transition name="fade">
    <div v-if="toast" class="toast" :class="toast.tone" role="status"><span v-html="svg('check', 15)"></span>{{ toast.text }}</div>
  </transition>
</div>`,
  };

  let theme = null;
  try { theme = localStorage.getItem("rune-theme"); } catch (e) { /* almacenamiento no disponible */ }
  createApp(App)
    .use(Quasar, { config: { dark: theme === "dark" ? true : theme === "light" ? false : "auto" } })
    .mount("#app");
})();
