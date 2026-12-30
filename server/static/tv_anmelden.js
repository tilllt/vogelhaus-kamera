/* Warteseite der Fernseher-Anmeldung: fragt regelmaessig nach, ob der Code
   auf dem Handy bestaetigt wurde. */
(() => {
  "use strict";
  const body = document.body;
  const url = body.dataset.statusUrl;
  const statusEl = document.getElementById("anmeldung-status");
  if (!url || !statusEl) return;

  const intervall = Math.max(2, parseInt(body.dataset.intervall || "2", 10)) * 1000;
  let fertig = false;

  async function frage() {
    if (fertig) return;
    try {
      const r = await fetch(url, { headers: { Accept: "application/json" } });
      const d = await r.json();
      if (d.status === "ok") {
        fertig = true;
        statusEl.textContent = "Angemeldet – die Galerie wird geöffnet …";
        location.href = d.weiter || "/tv";
        return;
      }
      if (d.status && d.status !== "wartet") {
        fertig = true;
        statusEl.textContent = (d.meldung || "Die Anmeldung hat nicht geklappt.") + " Bitte neuen Code holen.";
        return;
      }
      if (d.meldung) statusEl.textContent = d.meldung;
    } catch (e) {
      statusEl.textContent = "Warte auf Bestätigung …";
    }
    setTimeout(frage, intervall);
  }

  setTimeout(frage, 1000);
})();
