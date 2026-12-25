// A button on your website that opens the page where customers ask, in a corner. One line does it:
//   <script src="https://YOUR-ADDRESS/ask.js" async></script>
// It wears the color you chose there. data-text="Fragen?" says what stands on it, data-color="#0a5" gives
// it another color, data-side="left" the other corner.
// It sets no cookie, and loads nothing before someone presses it. Only when a question asked here waits for
// its answer, it notes that in the browser (a date, for 30 days at most) and looks on the next page whether the
// answer is there: then the button says so. Any element with data-ask, such as <a data-ask href="…">, opens
// the same.
(function () {
  var me = document.currentScript;
  if (!me || window.askHere) return;
  window.askHere = true;
  var home = new URL(me.src).origin, set = me.dataset;
  var says = { // what stands on it, and once an answer has come
    de: ["Fragen?", "Antwort da"], en: ["Questions?", "Answer here"], es: ["¿Preguntas?", "Hay respuesta"], fr: ["Une question ?", "Réponse arrivée"], it: ["Domande?", "C'è risposta"],
    nl: ["Vragen?", "Antwoord er"], pl: ["Pytania?", "Jest odpowiedź"], pt: ["Perguntas?", "Já há resposta"], tr: ["Soru mu var?", "Yanıt geldi"],
  };
  says = says[(document.documentElement.lang || navigator.language).slice(0, 2).toLowerCase()] || says.en;
  var text = set.text || says[0], color = /^[#a-z0-9(),.%\s-]+$/i.test(set.color || "") ? set.color : "#16161a", left = set.side === "left";
  // Dark words on a light color. A color by its name or in another way of writing gets white ones.
  var hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(color), on = "#fff";
  if (hex) {
    var full = hex[1].length === 3 ? hex[1].replace(/./g, "$&$&") : hex[1], light = 0;
    [0.2126, 0.7152, 0.0722].forEach(function (part, i) {
      var x = parseInt(full.substr(2 * i, 2), 16) / 255;
      light += part * (x <= 0.04045 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4));
    });
    if (1.05 / (light + 0.05) < 4.5) on = "#101012";
  }
  var host = document.createElement("div");
  var root = host.attachShadow({ mode: "open" });
  root.innerHTML =
    "<style>" +
    ":host{all:initial}*{box-sizing:border-box}" +
    ".b{position:fixed;z-index:2147483000;bottom:max(20px,env(safe-area-inset-bottom));" + (left ? "left" : "right") + ":20px;display:flex;align-items:center;gap:9px;height:52px;padding:0 20px 0 16px;border:0;border-radius:26px;background:" + color + ";color:" + on + ";font:600 16px/1 system-ui,sans-serif;cursor:pointer;box-shadow:0 8px 28px -8px rgb(0 0 0/.45);transition:transform .18s cubic-bezier(.2,.8,.2,1)}" +
    ".b i{position:absolute;top:-3px;right:-3px;width:16px;height:16px;border:3px solid #fff;border-radius:50%;background:#e5484d}.b i[hidden]{display:none}" +
    ".b:hover{transform:translateY(-2px)}.b:focus-visible{outline:3px solid " + on + ";outline-offset:-6px}.b[hidden]{display:none}" +
    ".f{position:fixed;z-index:2147483001;bottom:20px;" + (left ? "left" : "right") + ":20px;width:min(420px,calc(100vw - 40px));height:min(680px,calc(100dvh - 40px));border:0;border-radius:24px;background:#fff;color-scheme:light dark;box-shadow:0 24px 80px -16px rgb(0 0 0/.45),0 0 0 1px rgb(0 0 0/.08);transform-origin:bottom " + (left ? "left" : "right") + ";animation:in .24s cubic-bezier(.2,.8,.2,1)}" +
    ".f[hidden]{display:none}@keyframes in{from{opacity:0;transform:translateY(12px) scale(.97)}}" +
    "@media(prefers-color-scheme:dark){.f{background:#111}}" +
    "@media(max-width:520px){.f{inset:0;width:100vw;height:100dvh;border-radius:0}}" +
    "@media(prefers-reduced-motion:reduce){.b,.f{transition:none;animation:none}}@media print{.b,.f{display:none}}" +
    "</style><button class=b type=button aria-haspopup=dialog aria-expanded=false>" +
    '<svg width=22 height=22 viewBox="0 0 256 256" fill=currentColor aria-hidden=true><path d="M216 48H40a16 16 0 0 0-16 16v160a15.8 15.8 0 0 0 9.3 14.5A16 16 0 0 0 40 240a15.9 15.9 0 0 0 10.3-3.8l31.7-26.7H216a16 16 0 0 0 16-16V64a16 16 0 0 0-16-16Zm0 145.5H82.5a16 16 0 0 0-10.3 3.8L40 224V64h176Z"/></svg><span></span><i hidden></i></button>';
  var button = root.querySelector(".b"), dot = root.querySelector("i"), words = root.querySelector("span"), frame, back;
  words.textContent = text;
  // What the website keeps is only since when something is awaited: never what was asked, nor the link to it.
  function note(value) {
    try {
      if (value === null) localStorage.removeItem("ask-waits");
      else if (value) localStorage.setItem("ask-waits", value);
      return +localStorage.getItem("ask-waits") || 0;
    } catch (_) {
      return 0;
    }
  }
  function tell(what) {
    if (frame && frame.contentWindow) frame.contentWindow.postMessage({ ask: what }, home);
  }
  function make(shut) {
    frame = document.createElement("iframe");
    frame.className = "f";
    frame.title = text;
    frame.hidden = shut;
    frame.src = home + "/ask?in=1" + (shut ? "&shut=1" : "");
    // It may have been opened before it could hear so.
    frame.addEventListener("load", function () {
      tell(frame.hidden ? "shut" : "open");
    });
    root.appendChild(frame);
  }
  // On a phone this fills the screen: there the back button closes it, instead of leaving your website.
  var phone = matchMedia("(max-width:520px)"), pushed = false, deep = false; // deep: inside, back leads one step back first
  function open(e) {
    if (e) e.preventDefault();
    if (phone.matches && !pushed) {
      history.pushState(history.state, "");
      pushed = true;
    }
    back = (e && e.currentTarget) || button;
    if (!frame) make(false);
    frame.hidden = false;
    tell("open");
    button.hidden = true;
    button.setAttribute("aria-expanded", "true");
    frame.focus();
  }
  function shut() {
    if (!frame || frame.hidden) return;
    if (pushed) return history.back(); // popstate goes on
    hide();
  }
  function hide() {
    if (!frame || frame.hidden) return;
    frame.hidden = true;
    tell("shut");
    button.hidden = false;
    button.setAttribute("aria-expanded", "false");
    (back && back.isConnected ? back : button).focus();
  }
  button.addEventListener("click", open);
  addEventListener("message", function (e) {
    var d = e.data;
    if (e.origin !== home || !frame || e.source !== frame.contentWindow || !d) return;
    if (d.ask === "close") shut();
    if (d.ask === "deep") deep = !!d.on;
    if (d.ask === "state") {
      if (!d.waits && !d.news) note(null);
      else if (!note()) note(String(Date.now()));
      dot.hidden = !d.news;
      words.textContent = d.news ? says[1] : text;
    }
  });
  addEventListener("popstate", function () {
    if (pushed && deep && !frame.hidden) {
      history.pushState(history.state, "");
      return tell("back");
    }
    if (pushed) hide();
    pushed = false;
  });
  addEventListener("keydown", function (e) {
    if (e.key === "Escape") shut();
  });
  function start() {
    document.body.appendChild(host);
    document.addEventListener("click", function (e) {
      var a = e.target.closest && e.target.closest("[data-ask]");
      if (a) open({ preventDefault: function () { e.preventDefault(); }, currentTarget: a });
    });
    var since = note();
    if (since && Date.now() - since > 30 * 864e5) note(null);
    else if (since) (window.requestIdleCallback || setTimeout)(function () { if (!frame) make(true); });
  }
  if (document.body) start();
  else addEventListener("DOMContentLoaded", start);
})();
