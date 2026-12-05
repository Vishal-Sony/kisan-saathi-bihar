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
