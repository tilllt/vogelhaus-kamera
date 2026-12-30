/* Einstieg der Samsung-TV-App: merkt sich die Server-Adresse und öffnet
   die TV-Galerie des Servers (dort läuft die Bedienung mit der Fernbedienung). */
(() => {
  "use strict";
  const SCHLUESSEL = "vogelhaus.server";
  const form = document.getElementById("start-form");
  const feld = document.getElementById("server");
  const knopf = document.getElementById("start-knopf");
  const fehler = document.getElementById("start-fehler");

  const params = new URLSearchParams(location.search);
  const ausParam = params.get("server");
  let gespeichert = "";
  try { gespeichert = localStorage.getItem(SCHLUESSEL) || ""; } catch (e) { /* egal */ }
  feld.value = ausParam || gespeichert || "";

  function melden(text) {
    fehler.textContent = text;
    fehler.hidden = !text;
  }

  function adressePruefen(roh) {
    let text = (roh || "").trim();
    if (!text || /\s/.test(text)) return "";
    if (!/^https?:\/\//i.test(text)) text = "https://" + text;
    try {
      const u = new URL(text);
      if (u.protocol !== "http:" && u.protocol !== "https:") return "";
      // Nur richtige Rechnernamen oder IP-Adressen (kein "keine adresse !!").
      const host = u.hostname;
      if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$/i.test(host)) return "";
      if (host !== "localhost" && !host.includes(".")) return "";
      if (u.port && !/^[0-9]{1,5}$/.test(u.port)) return "";
      return u.origin;
    } catch (e) {
      return "";
    }
  }

  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    const ziel = adressePruefen(feld.value);
    if (!ziel) {
      melden("Bitte eine Adresse wie https://vogelhaus.example.com eingeben.");
      feld.focus();
      return;
    }
    try { localStorage.setItem(SCHLUESSEL, ziel); } catch (e) { /* egal */ }
    melden("");
    location.href = ziel + "/tv";
  });

  // Fernbedienung: Enter im Eingabefeld soll abschicken, hoch/runter wechselt.
  feld.addEventListener("keydown", (ev) => {
    if (ev.keyCode === 13) { ev.preventDefault(); form.requestSubmit ? form.requestSubmit() : knopf.click(); }
    if (ev.keyCode === 40) { ev.preventDefault(); knopf.focus(); }
  });
  knopf.addEventListener("keydown", (ev) => {
    if (ev.keyCode === 38) { ev.preventDefault(); feld.focus(); }
  });

  if (ausParam) {
    // Direktaufruf mit ?server=... (z. B. vom Entwicklerrechner)
    const ziel = adressePruefen(ausParam);
    if (ziel) location.href = ziel + "/tv";
  }
  feld.focus();
})();
