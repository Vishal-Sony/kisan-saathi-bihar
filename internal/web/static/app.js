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
