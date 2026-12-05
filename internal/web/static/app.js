// Progressive enhancement only: every page works without this file.
(() => {
  "use strict";

  // Read aloud: a small speaker button beside each piece of text. It uses the
  // phone's built-in speech engine, so it works offline. Shown on hover on
  // desktop and always on touch screens (see app.css).
  if ("speechSynthesis" in window) {
    const synth = window.speechSynthesis;
    const icon = '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M16 9a4 4 0 0 1 0 6M19 6a8 8 0 0 1 0 12"/></svg>';
    let current = null;
    const speak = (btn, text) => {
      synth.cancel();
      if (current === btn) { btn.classList.remove("speaking"); current = null; return; }
      if (current) current.classList.remove("speaking");
      const u = new SpeechSynthesisUtterance(text);
      u.lang = "en-IN";
      u.rate = 0.9;
      u.onend = () => { btn.classList.remove("speaking"); current = null; };
      btn.classList.add("speaking");
      current = btn;
      synth.speak(u);
    };
    // Also used by the chat to add a speaker button to each new reply.
    window.ksAddSay = (el, text) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "say-btn";
      btn.setAttribute("aria-label", "Read aloud");
      btn.innerHTML = icon;
      btn.addEventListener("click", (ev) => { ev.preventDefault(); speak(btn, text); });
      el.appendChild(btn);
    };
    const targets = "main h1, main h2, main p, main .steps li, main legend, main .field > label, main .tile .title, main .stat .label, main .facts dd, main .risk strong";
    document.querySelectorAll(targets).forEach((el) => {
      if (el.closest(".say-btn, .actions, .footer-note") || !el.textContent.trim()) return;
      const text = el.getAttribute("data-say") || el.textContent.trim();
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "say-btn";
      btn.setAttribute("aria-label", "Read aloud: " + text.slice(0, 60));
      btn.innerHTML = icon;
      btn.addEventListener("click", (ev) => { ev.preventDefault(); ev.stopPropagation(); speak(btn, text); });
      el.appendChild(btn);
    });
  }

  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});

  // Offline: estimate SellSmart locally when there is no network.
  const form = document.querySelector("form[data-offline='sell']");
  const out = document.getElementById("offline-result");
  if (!form || !out) return;
  const rupees = (n) => "₹" + Math.round(n).toLocaleString("en-IN");
  const inWindow = (m, w) => w && (w[0] <= w[1] ? m >= w[0] && m <= w[1] : m >= w[0] || m <= w[1]);
  form.addEventListener("submit", async (ev) => {
    if (navigator.onLine) return; // online: the server (with AI) answers
    ev.preventDefault();
    let rules;
    try { rules = await (await fetch("/offline-rules.json")).json(); } catch { return; }
    const f = new FormData(form);
    const crop = f.get("crop"), qtl = Number(f.get("quintals")), offer = Number(f.get("offer"));
    const msp = rules.msp[crop], local = rules.local[crop + "|" + form.dataset.zone];
    if (!msp || !(qtl > 0) || !(offer > 0)) return;
    // Mirrors the first rules in internal/advisor/sellsmart; the server remains the full decision.
    const gap = msp - offer, month = new Date().getMonth() + 1;
    let level = "warn", head = "Below MSP. Try other buyers first.";
    if (offer >= msp * 0.97) { level = "good"; head = "This is a fair offer. You can sell."; }
    else if (inWindow(month, rules.pacs[crop])) { level = "bad"; head = "Don't sell at " + rupees(offer) + ". PACS buys at MSP now."; }
    else if (local && offer < local) { level = "bad"; head = "Too low. Ask for at least " + rupees(local) + "."; }
    out.className = "card verdict verdict-" + level;
    out.hidden = false;
    out.querySelector("h2").textContent = head;
    out.querySelector("p").textContent = gap > 0
      ? "You lose " + rupees(gap) + " per quintal (" + rupees(gap * qtl) + " total) compared with the MSP of " + rupees(msp) + "."
      : "The offer is at or above the MSP of " + rupees(msp) + ".";
    out.scrollIntoView({ behavior: "smooth" });
  });
})();

// Chat: answers without a page reload, with optional voice input (browser speech recognition).
(() => {
  "use strict";
  const form = document.getElementById("chat-form");
  const log = document.getElementById("chat-log");
  if (!form || !log) return;
  const input = form.querySelector("#message");
  const add = (cls, build) => {
    const li = document.createElement("li");
    li.className = "bubble " + cls;
    build(li);
    log.appendChild(li);
    log.scrollTop = log.scrollHeight;
    return li;
  };
  const para = (text) => { const p = document.createElement("p"); p.textContent = text; return p; };

  form.addEventListener("submit", async (ev) => {
    const text = input.value.trim();
    if (!text || !navigator.onLine) return; // offline: let the normal form post show the browser's offline page
    ev.preventDefault();
    add("me", (li) => li.appendChild(para(text)));
    input.value = "";
    const wait = add("bot", (li) => { li.innerHTML = '<span class="typing" aria-label="Thinking"><span></span><span></span><span></span></span>'; });
    try {
      const res = await fetch("/chat", { method: "POST", headers: { "Accept": "application/json", "Content-Type": "application/x-www-form-urlencoded" }, body: new URLSearchParams({ message: text }) });
      const r = await res.json();
      wait.remove();
      add("bot" + (r.level ? " bot-" + r.level : ""), (li) => {
        li.appendChild(para(r.reply));
        if (r.steps && r.steps.length) {
          const ol = document.createElement("ol"); ol.className = "steps";
          r.steps.forEach((s) => { const it = document.createElement("li"); const sp = document.createElement("span"); sp.textContent = s; it.appendChild(sp); ol.appendChild(it); });
          li.appendChild(ol);
        }
        if (r.saved) { const p = para("Money you can protect: " + r.saved); p.className = "chat-saved"; li.appendChild(p); }
        if (window.ksAddSay) window.ksAddSay(li.firstChild, r.reply + (r.steps ? " " + r.steps.join(". ") : ""));
        if (r.link && /^(\/|tel:)/.test(r.link)) { const a = document.createElement("a"); a.className = "btn btn-ghost"; a.href = r.link; a.textContent = r.linkText || "Open"; li.appendChild(a); }
      });
    } catch {
      wait.remove();
      add("bot", (li) => li.appendChild(para("Network problem. Please try again, or tap Call me for free.")));
    }
  });

  const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
  const mic = document.getElementById("mic-btn");
  if (!SR || !mic) return;
  mic.hidden = false;
  const rec = new SR();
  rec.lang = "en-IN";
  rec.interimResults = false;
  rec.continuous = false;
  rec.onresult = (e) => { input.value = e.results[0][0].transcript; form.requestSubmit(); };
  rec.onend = () => mic.classList.remove("listening");
  // Explain failures instead of stopping silently. Some browsers (e.g. Brave) ship the
  // API but block the speech service, which fails at once with a "network" error.
  const reasons = {
    "not-allowed": "Please allow microphone access for this site, then tap the microphone again.",
    "service-not-allowed": "Voice input is turned off in this browser. Please type, or open the app in Chrome.",
    "network": "Voice input is not available in this browser. Please type your question, or open the app in Chrome.",
    "no-speech": "I did not hear anything. Tap the microphone and speak after it turns red.",
    "audio-capture": "No microphone found. Please type your question.",
  };
  rec.onerror = (e) => {
    mic.classList.remove("listening");
    if (e.error === "aborted") return;
    add("bot", (li) => li.appendChild(para(reasons[e.error] || "Voice input did not work. Please type your question.")));
  };
  mic.addEventListener("click", () => {
    if (mic.classList.contains("listening")) { rec.stop(); return; }
    mic.classList.add("listening");
    try { rec.start(); } catch { mic.classList.remove("listening"); }
  });
})();
