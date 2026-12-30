/* Vogelhaus am Fernseher – Galerie mit Fernbedienung.
   Kein innerHTML mit Serverdaten: alles ueber textContent. */
(() => {
  "use strict";

  const buehne = document.getElementById("tv-buehne");
  const gitter = document.getElementById("tv-gitter");
  const leer = document.getElementById("tv-leer");
  const hinweis = document.getElementById("tv-hinweis");
  const overlay = document.getElementById("tv-overlay");
  const gross = document.getElementById("tv-gross");
  const infoArt = document.getElementById("tv-art");
  const infoMeta = document.getElementById("tv-meta");
  const infoNotiz = document.getElementById("tv-notiz");
  const uhr = document.getElementById("tv-uhr");

  const api = buehne.dataset.api;
  const haus = buehne.dataset.haus || "";
  const statusFilter = buehne.dataset.status || "";

  const gesehen = new Set();
  let fotos = [];
  let index = 0;
  let imOverlay = false;
  let ersterLauf = true;

  const STATUS = {
    vorschlag: "Vorschlag",
    bestaetigt: "bestätigt",
    fehler: "Erkennung fehlgeschlagen",
    ohne_treffer: "kein Vogel erkannt",
    kein_anbieter: "",
    offen: "noch nicht erkannt"
  };

  function uhrTick() {
    if (!uhr) return;
    const d = new Date();
    uhr.textContent = d.toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" });
  }

  function apiURL() {
    const p = new URLSearchParams({ pro_seite: "48", seite: "1" });
    if (haus) p.set("haus", haus);
    if (statusFilter) p.set("status", statusFilter);
    return api + "?" + p.toString();
  }

  function datumText(iso) {
    const d = new Date(iso);
    if (isNaN(d)) return "";
    return d.toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit" }) + " " +
      d.toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" });
  }

  async function laden() {
    try {
      const r = await fetch(apiURL(), { headers: { Accept: "application/json" } });
      if (r.status === 401) {
        location.href = "/tv/anmelden";
        return;
      }
      if (!r.ok) throw new Error("HTTP " + r.status);
      const d = await r.json();
      fotos = d.fotos || [];
      zeichnen();
      hinweis.textContent = "";
    } catch (e) {
      hinweis.textContent = "Fotos konnten nicht geladen werden (" + e.message + "). Neuer Versuch in 15 Sekunden.";
      setTimeout(laden, 15000);
    }
  }

  function zeichnen() {
    const alterFokus = document.activeElement && document.activeElement.dataset
      ? document.activeElement.dataset.id : null;
    gitter.replaceChildren();
    leer.hidden = fotos.length > 0;

    fotos.forEach((f, i) => {
      const k = document.createElement("button");
      k.type = "button";
      k.className = "tv-karte";
      k.dataset.id = String(f.id);
      k.dataset.i = String(i);

      const img = document.createElement("img");
      img.src = f.bild;
      img.alt = "";
      img.loading = i < 12 ? "eager" : "lazy";

      const art = document.createElement("span");
      art.className = "k-art";
      art.textContent = f.art || "unbestimmt";

      const meta = document.createElement("span");
      meta.className = "k-meta";
      meta.textContent = datumText(f.empfangen_am) + (f.haus ? " · " + f.haus : "");

      k.append(img, art, meta);
      if (!ersterLauf && !gesehen.has(f.id)) {
        const neu = document.createElement("span");
        neu.className = "neu";
        neu.textContent = "NEU";
        k.append(neu);
      }
      gesehen.add(f.id);
      k.addEventListener("click", () => oeffne(i));
      gitter.append(k);
    });

    if (ersterLauf && fotos.length) {
      ersterLauf = false;
      fokussiere(0);
    } else if (alterFokus) {
      const el = gitter.querySelector('[data-id="' + alterFokus + '"]');
      if (el) el.focus();
    }
  }

  function spalten() {
    const teile = getComputedStyle(gitter).gridTemplateColumns.split(" ").filter(Boolean);
    return Math.max(1, teile.length);
  }

  function fokussiere(i) {
    const kinder = gitter.children;
    if (!kinder.length) return;
    index = Math.max(0, Math.min(kinder.length - 1, i));
    kinder[index].focus();
  }

  function oeffne(i) {
    index = i;
    imOverlay = true;
    overlay.hidden = false;
    zeigeOverlay();
  }

  function zeigeOverlay() {
    const f = fotos[index];
    if (!f) return;
    gross.src = f.bild;
    infoArt.textContent = f.art || f.art_wissenschaftlich || "unbestimmt";
    let meta = datumText(f.empfangen_am);
    if (f.haus) meta += " · " + f.haus;
    if (f.art_wissenschaftlich) meta += " · " + f.art_wissenschaftlich;
    if (f.art_konfidenz && f.art_status === "vorschlag") meta += " · " + Math.round(f.art_konfidenz * 100) + " %";
    const st = STATUS[f.art_status];
    if (st) meta += " · " + st;
    infoMeta.textContent = meta;
    infoNotiz.textContent = f.notiz ? "Notiz: " + f.notiz : "";
  }

  function schliesseOverlay() {
    imOverlay = false;
    overlay.hidden = true;
    fokussiere(index);
  }

  function keyName(ev) {
    switch (ev.keyCode) {
      case 37: return "links";
      case 38: return "oben";
      case 39: return "rechts";
      case 40: return "unten";
      case 13: return "ok";
      case 10009: case 461: case 8: case 27: return "zurueck";
      default: return "";
    }
  }

  window.addEventListener("keydown", (ev) => {
    const taste = keyName(ev) || ev.key;
    if (imOverlay) {
      if (taste === "links") { index = (index - 1 + fotos.length) % fotos.length; zeigeOverlay(); ev.preventDefault(); }
      else if (taste === "rechts") { index = (index + 1) % fotos.length; zeigeOverlay(); ev.preventDefault(); }
      else if (taste === "zurueck" || ev.key === "Escape") { schliesseOverlay(); ev.preventDefault(); }
      else if (taste === "ok") { ev.preventDefault(); }
      return;
    }
    if (!fotos.length) return;
    const sp = spalten();
    if (taste === "links") { fokussiere(index - 1); ev.preventDefault(); }
    else if (taste === "rechts") { fokussiere(index + 1); ev.preventDefault(); }
    else if (taste === "oben") { fokussiere(index - sp); ev.preventDefault(); }
    else if (taste === "unten") { fokussiere(index + sp); ev.preventDefault(); }
    else if (taste === "ok") { oeffne(index); ev.preventDefault(); }
    else if (taste === "zurueck") { buehne.scrollTo({ top: 0, behavior: "smooth" }); ev.preventDefault(); }
  });

  gitter.addEventListener("focusin", (ev) => {
    const t = ev.target;
    if (t && t.dataset && t.dataset.i !== undefined) index = parseInt(t.dataset.i, 10) || 0;
  });

  // Alle 60 Sekunden neue Fotos holen, ohne den Fokus zu verlieren.
  setInterval(() => { if (!imOverlay) laden(); }, 60000);
  setInterval(uhrTick, 10000);
  uhrTick();
  laden();
})();
