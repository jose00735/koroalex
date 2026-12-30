"use strict";
const $ = id => document.getElementById(id);
let s = null, raw = "", show = "all", known = new Set(), open = new Set(), first = true, drawn = {};

async function ask(what, said) {
  const r = await fetch("/" + what + (said === undefined ? "" : "?q=" + encodeURIComponent(said)));
  const text = await r.text();
  if (!r.ok) throw new Error(text || "No se pudo");
  return text;
}
// el("p.soft", "text", child, {onclick})
function el(name, ...inside) {
  const [tag, ...classes] = name.split(".");
  const e = document.createElement(tag);
  if (classes.length) e.className = classes.join(" ");
  for (const x of inside) {
    if (x === null || x === undefined || x === false) continue;
    if (typeof x === "object" && !(x instanceof Node)) for (const k in x) k in e ? e[k] = x[k] : e.setAttribute(k, x[k]);
    else e.append(x);
  }
  return e;
}
const icons = { check: "M5 12.5 10 17.5 19 7", cross: "M6 6 18 18M18 6 6 18", again: "M19.5 12a7.5 7.5 0 1 1-2.4-5.5M19.5 3v5h-5", send: "M4 12h15M13 6l6 6-6 6", open: "m9 5 7 7-7 7" };
function icon(name, more) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg"), path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  svg.setAttribute("viewBox", "0 0 24 24"); path.setAttribute("d", icons[name]); svg.append(path);
  for (const [k, v] of [["fill", "none"], ["stroke-width", "2.5"], ["stroke-linecap", "round"], ["stroke-linejoin", "round"]]) path.setAttribute(k, v); svg.setAttribute("aria-hidden", "true");
  if (more) svg.setAttribute("class", more);
  return svg;
}
function trouble(text) { $("trouble").textContent = text; $("trouble").hidden = !text; }
async function press(button, work, busy) {
  const was = button.textContent;
  button.disabled = true; if (busy) button.textContent = busy;
  try { await work(); trouble(""); } catch (e) { trouble(e.message); }
  button.disabled = false; if (busy) button.textContent = was;
  look();
}
const never = t => !t || t.startsWith("0001");
const clock = d => (d.getHours() % 12 || 12) + ":" + String(d.getMinutes()).padStart(2, "0") + (d.getHours() < 12 ? " a. m." : " p. m.");
function day(d) {
  const days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(d).setHours(0, 0, 0, 0)) / 864e5);
  if (days < 1) return "Hoy";
  if (days === 1) return "Ayer";
  return ["Domingo", "Lunes", "Martes", "Miércoles", "Jueves", "Viernes", "Sábado"][d.getDay()] + ", " + d.getDate() + " de " + ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"][d.getMonth()];
}
const when = t => { const d = new Date(t); return day(d) + ", " + clock(d); };
const say = text => "«" + text + "»";

// ---------------------------------------------------------------- the wall
function stage() {
  const c = s.contact, on = s.service === "active", ready = on && s.answers && !s.restart, read = ready && !never(c.read) && !s.stale;
  return { on, ready, read, used: read && !never(c.ordered) };
}
function wall() {
  const g = stage(), name = s.devices[0]?.name ?? "Kodi", c = s.contact;
  let look = "waiting", head, detail, phrase = "", act = null;
  if (!g.on) { look = "off"; head = "Koroalex está apagado"; detail = "Alexa no puede hacer nada hasta que lo enciendas."; act = ["Encender", "start"]; }
  else if (s.restart) { head = "Falta reiniciar"; detail = "Cambió la configuración o la versión. Reinicia para usarla."; act = ["Reiniciar Koroalex", "restart"]; }
  else if (!s.address) { look = "off"; head = "Sin red"; detail = "Conecta este computador a la red de la casa."; }
  else if (!g.ready) { look = "off"; head = "No contesta en la red"; detail = "Está encendido, pero el Echo no podría encontrarlo."; act = ["Reiniciar Koroalex", "restart"]; }
  else if (!s.allowed) { head = "Órdenes bloqueadas"; detail = "Alexa no puede hacer nada en este computador hasta que las permitas."; act = ["Permitir órdenes", "allow"]; }
  else if (!g.read) { head = s.stale ? "Alexa tiene la lista vieja" : "Alexa aún no te encuentra"; detail = "Dile a tu Echo:"; phrase = "Alexa, descubre dispositivos"; }
  else { look = "synced"; head = "Sincronizado con Alexa"; detail = g.used ? "Lista para lo que digas. Por ejemplo:" : "Ya conoce tus dispositivos. Da la primera orden:"; phrase = s.skill.seen ? "Alexa, abre " + s.skill.name : "Alexa, enciende " + name; act = ["Bloquear órdenes", "block"]; }
  document.documentElement.dataset.wall = look;
  $("headline").textContent = head; $("detail").textContent = detail;
  $("phrase").textContent = phrase ? say(phrase) : ""; $("phrase").hidden = !phrase;
  $("act").hidden = !act; $("act").classList.toggle("quiet", act?.[1] === "block"); if (act) { $("act").textContent = act[0]; $("act").onclick = () => press($("act"), () => ask(act[1]), "Un momento"); }
  const facts = [["Este computador", s.address || "sin red"]];
  if (c.echo) facts.push(["Echo", c.echo]);
  const last = c.ordered > c.read ? c.ordered : c.read;
  if (!never(last)) facts.push(["Último contacto", when(last)]);
  $("facts").replaceChildren(...facts.flatMap(([a, b]) => [el("dt", a), el("dd", b)]));
}

// ---------------------------------------------------------------- history
const from = { echo: "Alexa", skill: "Alexa, frase libre", pc: "Este computador", kodi: "Al abrir Kodi" };
function history() {
  const words = $("search").value.trim().toLowerCase();
  const all = s.history, some = all.filter(e => (show === "all" || (show === "done") === e.done) && (e.said + " " + e.answer).toLowerCase().includes(words));
  $("forget").hidden = !all.length;
  const out = []; let last = "";
  for (const e of some) {
    const d = new Date(e.time), title = day(d);
    if (title !== last) out.push(el("h2", last = title));
    const fresh = !first && !known.has(e.time);
    out.push(el("div.entry" + (e.done ? "" : ".failed") + (fresh ? ".new" : ""), el("time", clock(d)), icon(e.done ? "check" : "cross", "mark"),
      el("div", el("b", e.said, { title: e.said }), el("span.answer", e.answer || "Sin respuesta", { title: e.answer })), el("span.from", from[e.from] ?? e.from),
      el("button", icon("again"), { title: "Repetir", "aria-label": "Repetir: " + e.said, onclick: () => attempt(e.said) })));
  }
  all.forEach(e => known.add(e.time)); first = false;
  if (!out.length) out.push(all.length ? el("div.empty", el("h2", "Ninguna orden coincide"), el("p", "Cambia la búsqueda o elige «Todas»."))
    : el("div.empty", el("h2", "Aquí aparecerá cada orden"), el("p", "Qué se pidió, a qué hora, quién la pidió y si se pudo hacer. Escribe una arriba para probar, o dísela a Alexa.")));
  $("list").replaceChildren(...out);
}
let busy = false;
async function attempt(text) {
  text = text.trim();
  if (!text || busy) return;
  busy = true; $("send").disabled = true;
  const r = $("result"); r.hidden = false; r.className = ""; r.textContent = "Haciendo: " + text;
  try { r.textContent = (await ask("order", text)).trim(); trouble(""); } catch (e) { r.className = "bad"; r.textContent = e.message; }
  busy = false; $("send").disabled = false;
  await look();
  if (s?.history[0] && !s.history[0].done && s.history[0].said === text) r.className = "bad";
}

// ---------------------------------------------------------------- the guide
function steps() {
  const g = stage(), c = s.contact, name = s.devices[0]?.name ?? "Kodi";
  const button = (text, what) => { const b = el("button.do", text); b.onclick = () => press(b, () => ask(what), "Un momento"); return b; };
  const list = [
    ["Encender Koroalex", g.on, [g.on ? el("p", s.enabled ? "Arranca solo con tu sesión." : "Está encendido, pero no arrancará solo la próxima vez.") : el("p", s.problem ? "Lo último que dijo: " + s.problem : "Es el programa que recibe las órdenes."), g.on && s.enabled ? null : button("Encender siempre", "start")]],
    ["Estar en la red de la casa", g.ready, [el("p", s.address ? "Este computador es " + s.address + ". El Echo tiene que estar en la misma red Wi-Fi, no en la de invitados." : "Este computador no tiene red."),
      g.on && s.port !== 80 && el("p", "Los Echo solo buscan en el puerto 80, y en tu configuración está el " + s.port + "."), g.on && !g.ready && button("Reiniciar Koroalex", "restart")]],
    ["Que Alexa encuentre tus dispositivos", g.read, g.read ? [el("p", "El Echo leyó la lista: " + s.devices.map(d => d.name).join(", ") + ".")] : [
      el("p", "Dile a tu Echo:"), el("p.say", say("Alexa, descubre dispositivos")), el("p", "Tarda cerca de un minuto. Deja esta ventana abierta: el paso se marca solo cuando el Echo lee la lista."),
      el("p", never(c.searched) ? "Aún no ha llegado ninguna búsqueda desde la red." : "Última búsqueda que llegó desde la red: " + when(c.searched) + " Puede ser del Echo o de otro aparato, como un televisor."),
      el("p", "También sirve la app Alexa: Dispositivos, el signo +, Añadir dispositivo, Otro, Wi-Fi, Buscar. Los nombres cambian un poco según la versión.")]],
    ["Dar la primera orden", g.used, g.used ? [el("p", "Última orden: " + when(c.ordered))] : [el("p.say", say("Alexa, enciende " + name))]],
  ];
  const now = list.findIndex(x => !x[1]);
  $("steps").replaceChildren(...list.map(([title, done, inside], i) => {
    const li = el("li." + (done ? "done" : i === now ? "now" : "later"), el("span.n", done ? icon("check") : String(i + 1)), el("div.in", el("h3", title), ...(done || i === now ? inside : [])));
    if (i === now) li.setAttribute("aria-current", "step");
    return li;
  }));
}
function code(text) {
  const b = el("button", "Copiar");
  b.onclick = async () => { try { await ask("copy", text); b.textContent = "Copiado"; setTimeout(() => b.textContent = "Copiar", 1600); } catch (e) { trouble(e.message); } };
  return el("div.code", el("code", text), b);
}
function act(text, what, after) { const b = el("button.do", text); b.onclick = () => press(b, async () => { await ask(what); if (after) { b.textContent = after; await new Promise(r => setTimeout(r, 1400)); b.textContent = text; } }); return b; }
function help() {
  const p = (...t) => el("p", ...t), b = t => el("b", t), ol = (...items) => el("ol", ...items.map((i, n) => el("li", el("i", n + 1 + "."), el("div", ...[].concat(i)))));
  const topics = [
    ["words", "Qué puedes decir", "", () => [
      el("table.words", ...s.devices.flatMap(d => d.say.map((t, i) => el("tr", el("td", b(say(t))), el("td", d.means[i] ?? ""))))),
      p("Para cambiar nombres o añadir cosas, edita la configuración. Después reinicia Koroalex y di otra vez «Alexa, descubre dispositivos»."), act("Abrir la configuración", "settings")]],
    ["none", "Alexa no encuentra nada", "", () => [ol(
      [b("La misma red. "), "En la app Alexa, abre tu Echo y mira su Wi-Fi. Tiene que ser la de este computador."],
      [b("Aislamiento en el router. "), "Algunos impiden que los aparatos se vean entre sí («aislamiento de AP» o «de clientes»). Desactívalo."],
      [b("Un cortafuegos. "), "Si instalaste uno, permite el puerto 80 TCP y el 1900 UDP desde la red de la casa."],
      [b("Una VPN. "), "Apágala en este computador mientras Alexa busca."],
      [b("Reiniciar los dos. "), "Desconecta el Echo diez segundos, reinicia Koroalex y vuelve a buscar."]), act("Reiniciar Koroalex", "restart", "Reiniciado")]],
    ["before", "Antes funcionaba y ahora no responde", "", () => [
      p("El computador tiene que estar despierto y con tu sesión abierta."),
      p("Si el router le dio otra dirección (ahora es ", b(s.address || "ninguna"), "), di «Alexa, descubre dispositivos». Para que no se repita, reserva esa dirección en el router."),
      p("Si un dispositivo sale dos veces, borra el viejo en la app Alexa.")]],
    s.routines.length && ["routine", "Usar frases naturales, como «" + s.routines[0].phrase + "»", s.routines.length + " rutinas", () => [
      p("Alexa trata cada cosa como una lámpara: enciende, apaga y por ciento. Para decir otras palabras, crea una rutina en la app Alexa por cada frase que quieras. Se hace una sola vez."),
      ol("Más, Rutinas, el signo +.", "«Cuando digas»: escribe la frase.", "Añade una acción: Casa digital, el dispositivo, y elige Encender o Apagar. Guarda."),
      el("p", "¿Prefieres hablar sin frases fijas? ", el("button.link", "Prepara la skill, paso a paso", { onclick: () => tab("skill") })),
      el("table.words.pairs", el("tr", el("th", "Cuando digas"), el("th", "Dispositivo"), el("th", "Acción")), ...s.routines.map(r => el("tr", el("td", b(r.phrase)), el("td", r.device), el("td", r.off ? "Apagar" : "Encender")))),
      p("Empieza por las que más uses. No pongas «Computador» en un grupo de Alexa.")]],
  ];
  $("help").replaceChildren(...topics.filter(Boolean).map(([id, title, note, body]) => {
    const is = open.has(id), box = el("div.help" + (is ? ".open" : ""));
    const button = el("button", icon("open"), el("span", title), note && el("small", note), { onclick: () => { open.has(id) ? open.delete(id) : open.add(id); help(); $("help").querySelector(`[data-id=${id}]`).focus(); } });
    button.dataset.id = id; button.setAttribute("aria-expanded", is);
    box.append(button); if (is) box.append(el("div.body", ...body()));
    return box;
  }));
}

// ---------------------------------------------------------------- the private skill, step by step
let opened = null, typed = "";
// a drawing of the page on the other side: what is touched there is yellow
function screen(title, note, ...rows) {
  return el("figure.screen", el("p.bar", title), el("div.rows", ...rows), el("figcaption", note));
}
const row = (label, ...what) => el("div.row", el("span", label), el("div", ...what));
const hit = t => el("b.hit", t), plainBox = t => el("span.box", t), typedBox = t => el("span.box.hit", t);
function lesson() {
  const k = s.skill, t = k.tunnel, name = s.devices[0]?.name ?? "Kodi", marks = new Set(s.guide), b = x => el("b", x), p = (...x) => el("p", ...x);
  const address = t.open ? t.address + "/alexa" : ""; // before that the name exists nowhere
  const micro = (...items) => el("ol.micro", ...items.map((x, n) => el("li", el("i", n + 1 + "."), el("div", ...[].concat(x)))));
  const mark = id => { const x = el("button.do", marks.has(id) ? "Marcar como pendiente" : "Ya lo hice"); if (marks.has(id)) x.className = "quiet"; x.onclick = () => press(x, async () => { await ask("mark", id); opened = null; }); return x; };
  const wait = text => el("p.wait", text);
  const console_ = () => act("Abrir la consola de Alexa", "console");

  const list = [
    ["account", "Entra a Amazon con la cuenta de tu Echo", "2 min", marks.has("account"), () => [
      p("La skill será solo tuya: no se publica, y solo la verán los Echo de esa cuenta."),
      micro([b("Mira qué cuenta usa tu Echo. "), "En la app Alexa: Más, Configuración. Arriba o en el perfil sale la cuenta."],
        [b("Abre la consola "), "y entra con ese mismo correo y contraseña. ", el("div", console_())],
        [b("La primera vez "), "te pide nombre, país y aceptar las condiciones de desarrollador. Si pregunta por cobros o ingresos, no los necesitas."]),
      el("p.note", b("Tiene que ser la misma cuenta. "), "Si entras con otra, todo parecerá correcto, pero el Echo dirá que no conoce tu skill."), mark("account")]],

    ["tailscale", "Instala Tailscale", "3 min", t.login, () => [
      p("Amazon necesita una dirección de internet para mandarte lo que dices. Tailscale te da una sin tocar el router."),
      micro(["Abre una terminal, pega esto y pulsa Enter. Te pedirá la contraseña de este computador.", code("sudo pacman -S --needed tailscale && sudo systemctl enable --now tailscaled")],
        ["Después pega esto. ", code("sudo tailscale up --hostname=pc")],
        ["Saldrá un enlace que empieza por ", b("login.tailscale.com"), ". Ábrelo y crea la cuenta, por ejemplo con Google."],
        "Cuando la página diga que está conectado, vuelve aquí."),
      el("p.note", b("«pc» es a propósito. "), "El nombre del computador queda en un registro público de certificados. Así no aparece el verdadero."),
      wait(t.installed ? "Tailscale ya está instalado. Falta entrar a la cuenta. Este paso se marca solo." : "Aún no está instalado. Este paso se marca solo.")]],

    ["address", "Abre tu dirección", "2 min", t.open, () => [
      micro(["Pega esto en la terminal:", code("sudo tailscale funnel --bg " + k.port)],
        ["La primera vez muestra un enlace para permitir ", b("Funnel"), ". Ábrelo y acepta. Si la terminal no sigue sola, pega la orden otra vez."],
        ["Al final muestra una dirección parecida a ", b("https://pc.algo.ts.net"), ". No tienes que copiarla: Koroalex la lee."]),
      el("p.note", b("Qué queda abierto. "), "Solo la puerta de la skill, no tus archivos ni tu pantalla. Koroalex rechaza toda orden que Amazon no haya firmado para tu skill."),
      t.open ? el("div.stack", p("Tu dirección:"), code(address)) : wait("Aún no está abierta. Este paso se marca solo.")]],

    ["create", "Crea la skill", "3 min", marks.has("create") || k.on, () => [
      p("La consola está en inglés. Los dibujos muestran en amarillo lo que tienes que tocar o escribir."),
      micro(["En la consola, pulsa ", hit("Create Skill"), " ", el("div", console_())],
        ["Ponle nombre y elige el idioma.", screen("Name, Locale", "Dibujo aproximado: Amazon cambia sus páginas de vez en cuando.",
          row("Name your Skill", typedBox("Mi Netflix")), row("Primary locale", typedBox("Spanish (MX)"), plainBox("Spanish (US)"), plainBox("Spanish (ES)")), row("", hit("Next"))),
          el("p.note", b("El idioma debe ser el de tu Echo. "), "Míralo en la app Alexa: Dispositivos, tu Echo, el engranaje, Idioma. «Español (México)» es Spanish (MX) y «Español (Estados Unidos)» es Spanish (US). Si no coinciden, el Echo no la encuentra.")],
        ["Elige estas tres cosas.", screen("Experience, Model, Hosting service", "Si no ves «Custom», busca en «Remaining models».",
          row("Type of experience", hit("Other")), row("Model", hit("Custom"), plainBox("Smart Home"), plainBox("Music")), row("Hosting services", plainBox("Alexa-hosted"), hit("Provision your own")), row("", hit("Next")))],
        ["Si pide una plantilla, elige ", hit("Start from Scratch"), " y ", hit("Next"), ". En el resumen pulsa ", hit("Create Skill"), " y espera cerca de un minuto."]),
      mark("create")]],

    ["model", "Enséñale a entenderte", "3 min", marks.has("model"), () => [
      p("Es un texto largo con más de mil maneras de pedir las cosas. Koroalex lo escribe por ti."),
      micro(["Cópialo desde aquí.", el("div", act("Copiar el modelo", "model", "Copiado"))],
        ["En el menú izquierdo de tu skill abre ", b("Interaction Model"), " y luego ", hit("JSON Editor"), "."],
        ["Haz clic dentro del texto, selecciónalo todo con ", b("Ctrl + A"), " y pega con ", b("Ctrl + V"), ".", screen("JSON Editor", "El texto que había se reemplaza por completo.",
          row("Arriba", hit("1. Save"), hit("2. Build skill")), row("El texto", typedBox("{ \"interactionModel\": { \"languageModel\": …")))],
        ["Pulsa ", hit("Save"), " y después ", hit("Build skill"), ". Tarda uno o dos minutos: espera el aviso de que terminó bien."]),
      el("p.note", b("¿Rechaza el nombre «" + k.name + "»? "), "Cambia ", b("skill: name:"), " en la configuración por dos palabras tuyas, reinicia Koroalex y repite este paso. ", el("div.stack", act("Abrir la configuración", "settings"))),
      mark("model")]],

    ["endpoint", "Dile a dónde mandar tus órdenes", "2 min", marks.has("endpoint"), () => [
      micro(["En el menú izquierdo abre ", hit("Endpoint"), " y elige ", hit("HTTPS"), "."],
        address ? ["Copia tu dirección. Termina en ", b("/alexa"), ".", code(address)] : [b("Falta tu dirección. "), "Haz primero el paso 3 y aparecerá aquí lista para copiar."],
        ["Pégala en ", b("Default Region"), " y elige el certificado de la primera opción.", screen("Endpoint", "Las demás regiones se quedan vacías.",
          row("Service Endpoint Type", plainBox("AWS Lambda ARN"), hit("HTTPS")), row("Default Region", typedBox(address || "https://pc.algo.ts.net/alexa")),
          row("Certificado", typedBox("My development endpoint has a certificate from a trusted certificate authority")), row("Arriba", hit("Save")))],
        ["Pulsa ", hit("Save"), "."]),
      mark("endpoint")]],

    ["id", "Conecta la skill con este computador", "1 min", k.on, () => {
      const field = el("input", { value: typed, placeholder: "amzn1.ask.skill…", spellcheck: false, autocomplete: "off", "aria-label": "Id de la skill" });
      field.oninput = () => { typed = field.value; };
      const save = el("button", k.on ? "Cambiar" : "Guardar", { type: "submit" }), form = el("form.field", field, save);
      form.onsubmit = e => { e.preventDefault(); press(save, async () => { await ask("skill", typed.trim()); await ask("restart"); typed = ""; opened = null; }, "Un momento"); };
      const paste = el("button.do", "Pegar lo copiado");
      paste.onclick = () => press(paste, async () => { typed = await ask("paste"); field.value = typed; });
      return [
        micro(["En la consola, vuelve a la lista de skills. ", el("div", console_())],
          ["Debajo del nombre de tu skill pulsa ", hit("Copy Skill ID"), "."],
          ["Tráelo aquí y guarda. Koroalex se reinicia solo.", el("div.stack", paste), form]),
        k.on && p("Guardado: ", b(k.id))];
    }],

    ["reach", "Comprueba que la dirección llega", "1 min", k.reached || k.seen, () => [
      micro(["En el teléfono, apaga el Wi-Fi y usa los datos móviles. Así pruebas desde fuera de la casa."],
        address ? ["Abre esta dirección en el navegador:", el("p.address", address)] : [b("Tu dirección aún no está abierta. "), "Termina el paso 3 y aparecerá aquí."],
        ["Tiene que decir ", b("«Funciona: esta dirección llega»"), "."], "Vuelve a encender el Wi-Fi."),
      el("p.note", b("¿No abre? "), "Recién creada puede tardar unos diez minutos en existir en internet. Si dice «502», falta el paso 7."),
      wait("Este paso se marca solo cuando alguien abre la dirección.")]],

    ["test", "Actívala en tu Echo", "1 min", marks.has("test") || k.seen, () => [
      micro(["En la consola abre tu skill y la pestaña ", hit("Test"), ", arriba."],
        ["Cambia «Off» por «Development».", screen("Test", "«Development» la activa solo para tu cuenta.", row("Skill testing is enabled in", plainBox("Off"), hit("Development"), plainBox("Live")), row("Escribe para probar", typedBox("abre " + k.name)))],
        "Escribe ahí la frase del dibujo. Si contesta algo, la conexión sirve."),
      mark("test")]],

    ["speak", "Háblale", "", k.seen, () => [
      p("Dile a tu Echo:"), el("p.say", say("Alexa, abre " + k.name)),
      p("Si " + name + " está apagado, pregunta si lo enciende. Responde «sí» y luego di una película."), p("O todo de una vez:"), el("p.say", say("Alexa, dile a " + k.name + " que ponga Matrix")),
      k.seen ? p("Última vez que habló con este computador: " + when(s.contact.skill)) : wait("Este paso se marca solo cuando Amazon mande tu primera orden.")]],
  ];

  const now = list.find(x => !x[3])?.[0], shown = opened ?? now, count = list.filter(x => x[3]).length;
  const tip = (title, ...body) => { const id = "tip:" + title, is = open.has(id), box = el("div.help" + (is ? ".open" : "")), x = el("button", icon("open"), el("span", title)); x.setAttribute("aria-expanded", is);
    x.onclick = () => { is ? open.delete(id) : open.add(id); lesson(); [...$("skill").querySelectorAll(".help > button")].find(y => y.textContent === title)?.focus(); }; box.append(x); if (is) box.append(el("div.body", ...body)); return box; };
  const table = (...rows) => el("table.words", ...rows.map(([a, c]) => el("tr", el("td", b(say(a))), el("td", c))));
  $("skill").replaceChildren(
    el("header.lead", el("h2", now ? "Pide lo que quieras, con tus palabras" : "Tu skill está lista"),
      p(now ? "Una skill privada le pasa a este computador la frase completa. Se prepara una vez, en unos veinte minutos. Puedes parar y seguir otro día." : "Alexa ya le pasa tus frases a este computador."),
      el("div.progress", el("div.bars", { "aria-hidden": "true" }, ...list.map(x => el("i" + (x[3] ? ".full" : x[0] === now ? ".half" : "")))), el("span", count + " de " + list.length + " pasos"))),
    k.refused && el("p.note", b("La última petición se rechazó: "), ({ "another skill": "el id guardado no es el de la skill que llamó. Repite el paso 7.", "old request": "el reloj de este computador no está en hora." })[k.refused] ?? k.refused),
    el("ol.lesson", ...list.map(([id, title, time, done, body], i) => {
      const is = id === shown, head = el("button", el("span.n", done ? icon("check") : String(i + 1)), el("h3", title), !done && time && el("small", time));
      head.dataset.step = id; head.setAttribute("aria-expanded", is);
      head.onclick = () => { opened = is ? "" : id; lesson(); $("skill").querySelector(`[data-step=${id}]`).focus(); };
      const li = el("li" + (done ? ".done" : id === now ? ".now" : ".later") + (is ? ".open" : ""), head, is && el("div.inside", ...body()));
      if (id === now) li.setAttribute("aria-current", "step");
      return li;
    })),
    el("h2", "Qué puedes decir"),
    p("Empieza por «Alexa, dile a " + k.name + " que…», o abre " + k.name + " y di solo la orden. No hay que decirlo exacto."),
    table(["quiero ver Matrix", "Busca y pone la película"], ["ponme algo para reírnos", "Escoge una comedia"], ["ponga el capítulo dos de la temporada uno de Chernobyl", "Un episodio exacto"], ["espérate un momento", "Pausa"], ["adelántela diez minutos", "Avanza"], ["quítame esas letras", "Sin subtítulos"], ["cuánto le falta", "Lo dice en voz alta"], ["más pasito", "Baja el volumen"], ["se cierre", "Cierra " + name]),
    el("h2", "Para el computador no hace falta la skill"),
    p("«" + k.name + "» es para películas. Lo del computador se pide directo, sin ese nombre."),
    el("table.words.pairs", el("tr", el("th", "Di"), el("th", "Qué hace falta")),
      ...s.devices.some(d => d.name === "Computador") ? [el("tr", el("td", b(say("Alexa, apaga el computador"))), el("td", "Nada. Tienes 30 segundos para cancelar"))] : [],
      ...s.routines.filter(x => ["Bloqueo", "Reinicio", "Suspensión", "Escritorio"].includes(x.device)).map(x => el("tr", el("td", b(say("Alexa, " + x.phrase))), el("td", "Rutina: Casa digital, " + x.device + ", " + (x.off ? "Apagar" : "Encender"))))),
    el("h2", "A prueba de olvidos"),
    p("Si alguien en casa no recuerda el nombre, que funcione igual. Crea estas dos rutinas una sola vez, en la app Alexa: Más, Rutinas, el signo +."),
    el("table.words.pairs", el("tr", el("th", "Cuando digas"), el("th", "Acción")),
      ...["quiero ver una película", "abre netflix", "pon netflix"].map((x, i) => el("tr", el("td", b(x)), el("td", i ? "La misma" : "Skills, Tus skills, " + k.name))),
      ...["cierra netflix", "cierra " + k.name].map((x, i) => el("tr", el("td", b(x)), el("td", i ? "La misma" : "Casa digital, " + name + ", Apagar")))),
    p("La primera abre la conversación y Alexa pregunta qué quieres ver. Si tu app deja añadir varias frases a una rutina, ponlas juntas; si no, haz una rutina por frase."),
    s.left.length > 0 && p("Para que no se crucen, Koroalex ya no ofrece estos dispositivos, porque la skill hace lo mismo: " + s.left.join(", ") + ". Si aún salen en la app Alexa, bórralos allí."),
    el("h2", "Si algo falla"),
    tip("Alexa dice que no conoce «" + k.name + "»", micro([b("La cuenta. "), "La consola y el Echo tienen que usar la misma."], [b("El idioma. "), "El de la skill y el del Echo tienen que ser iguales, también el país."], [b("El modelo. "), "Vuelve al paso 5 y pulsa Build skill otra vez."], [b("La prueba. "), "En la pestaña Test tiene que decir Development."])),
    tip("Alexa dice que hubo un problema con la respuesta", micro([b("El computador. "), "Tiene que estar despierto y con tu sesión abierta."], [b("La dirección. "), "Repite el paso 8 desde el teléfono."], [b("El Endpoint. "), "Tiene que terminar en /alexa y llevar el certificado de la primera opción."])),
    tip("Alexa dice «" + name + " no es compatible con esto»", p("Pasa con frases como «cierra " + k.name + "». Alexa solo le pasa la frase a la skill si empieza por «abre " + k.name + "» o «dile a " + k.name + " que…»."),
      p("Di «Alexa, dile a " + k.name + " que se cierre». O crea una rutina en la app Alexa: «Cuando digas», escribe «cierra " + k.name + "»; acción, Casa digital, " + name + ", Apagar.")),
    tip("Alexa pone otra cosa o abre otra app", p("Di siempre «" + k.name + "». Si solo dices «Netflix», Alexa usa el dispositivo o la app de Netflix."), p("Para detener la película di «Alexa, dile a " + k.name + " que quite la película». «Alexa, para» se lo queda el Echo.")),
    tip("Quitarlo todo", p("Cierra la dirección de internet. Los dispositivos de la casa siguen funcionando."), code("sudo tailscale funnel reset"), p("Para borrar la skill, elimínala en la consola de Alexa.")));
}

// ---------------------------------------------------------------- life
const tabs = ["history", "link", "skill"];
function tab(name) {
  for (const t of tabs) { $("t-" + t).setAttribute("aria-selected", t === name); $("t-" + t).tabIndex = t === name ? 0 : -1; $(t).hidden = t !== name; }
}
// only what changed is drawn again, so nothing jumps under the pointer
function draw(part, key, f) { key = JSON.stringify(key); if (drawn[part] !== key) { drawn[part] = key; f(); } }
let looking = false;
async function look() {
  if (looking) return;
  looking = true;
  try {
    const text = await ask("state");
    if (text !== raw) {
      raw = text; const before = s; s = JSON.parse(text);
      document.documentElement.dataset.theme = s.theme;
      const { history: h, ...rest } = s;
      draw("wall", rest, wall); draw("history", [h, new Date().toDateString()], history); draw("steps", rest, steps);
      draw("help", [s.devices, s.routines, s.address], help);
      draw("skill", [s.devices, s.routines, s.left, s.skill, s.guide, s.contact.skill], lesson);
      if (!before && !s.synced) tab("link");
    }
    if (looking === true && $("trouble").dataset.look) { trouble(""); delete $("trouble").dataset.look; }
  } catch (e) { trouble(e.message); $("trouble").dataset.look = 1; }
  looking = false;
}
$("t-history").onclick = () => tab("history"); $("t-link").onclick = () => tab("link"); $("t-skill").onclick = () => tab("skill");
document.querySelector("nav").onkeydown = e => { if (e.key === "ArrowLeft" || e.key === "ArrowRight") { const to = tabs[(tabs.findIndex(x => !$(x).hidden) + (e.key === "ArrowLeft" ? 2 : 1)) % 3]; tab(to); $("t-" + to).focus(); } };
$("try").onsubmit = e => { e.preventDefault(); attempt($("order").value); $("order").value = ""; };
$("search").oninput = () => s && history();
for (const b of document.querySelectorAll("[data-show]")) b.onclick = () => { show = b.dataset.show; document.querySelectorAll("[data-show]").forEach(x => x.setAttribute("aria-pressed", x === b)); if (s) history(); };
let sure = 0;
$("forget").onclick = () => {
  const b = $("forget"), back = () => { clearTimeout(sure); sure = 0; b.classList.remove("sure"); b.textContent = "Borrar historial"; };
  if (!sure) { b.classList.add("sure"); b.textContent = "¿Borrar todo?"; sure = setTimeout(back, 4000); return; }
  back(); press(b, () => ask("forget"));
};
// Servo draws the icons apart from the style sheet, so each one is given the colour of its text.
let painting = 0;
function paint() {
  painting = 0;
  for (const svg of document.querySelectorAll("svg")) {
    const colour = getComputedStyle(svg).color, path = svg.firstChild;
    if (path.getAttribute("stroke") === colour) continue;
    const fresh = svg.cloneNode(true); fresh.firstChild.setAttribute("stroke", colour); svg.replaceWith(fresh);
  }
}
const repaint = () => { painting ||= requestAnimationFrame(paint); };
new MutationObserver(repaint).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "data-theme", "data-wall", "aria-selected", "aria-expanded"] });
for (const e of ["pointerover", "pointerout", "focusin", "focusout"]) document.addEventListener(e, repaint);

$("send").append(icon("send")); repaint();
look(); setInterval(look, 2000);
