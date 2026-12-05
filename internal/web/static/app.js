// Progressive enhancement only: every page works without this file.
(() => {
  "use strict";
  // Read aloud: uses the phone's built-in speech engine, so it works offline.
  const speakBtn = document.getElementById("read-aloud");
  if (speakBtn && "speechSynthesis" in window) {
    speakBtn.hidden = false;
    speakBtn.addEventListener("click", () => {
      const synth = window.speechSynthesis;
      if (synth.speaking) { synth.cancel(); return; }
      const src = document.querySelector("[data-speak]");
      const text = src ? src.getAttribute("data-speak") : document.querySelector("main").innerText;
      const u = new SpeechSynthesisUtterance(text);
      u.lang = "en-IN";
      u.rate = 0.9;
      synth.speak(u);
    });
  }
})();

// Offline support: cache pages, and estimate SellSmart locally when there is no network.
(() => {
  "use strict";
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});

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
    out.className = "verdict verdict-" + level;
    out.hidden = false;
    out.querySelector("h2").textContent = head;
    out.querySelector("p").textContent = gap > 0
      ? "You lose " + rupees(gap) + " per quintal (" + rupees(gap * qtl) + " total) compared with the MSP of " + rupees(msp) + "."
      : "The offer is at or above the MSP of " + rupees(msp) + ".";
    out.setAttribute("data-speak", head + " " + out.querySelector("p").textContent);
    out.scrollIntoView({ behavior: "smooth" });
  });
})();
