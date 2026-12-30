#!/usr/bin/env python3
"""
Vogelhaus-Empfaenger
====================

Dieses kleine Programm laeuft auf einem Computer (Windows, Mac oder Linux)
im selben WLAN wie die Vogelhaus-Kamera.

Es nimmt die Fotos der ESP32-CAM entgegen, speichert sie im Ordner "fotos"
und zeigt sie unter http://localhost:8000/ in einer Galerie an.

Starten:
    python3 empfaenger.py

Optionen:
    python3 empfaenger.py --port 8000 --ordner fotos

Es werden nur Programme aus der Python-Standardbibliothek benutzt.
Du musst also nichts extra installieren, nur Python 3.
"""

import argparse
import html
import os
import re
import sys
import time
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, unquote, urlparse

MAX_FOTO_GROESSE = 5 * 1024 * 1024  # 5 Megabyte pro Foto sind genug


def sauberer_name(text: str) -> str:
    """Macht aus einem Namen etwas, das sicher als Dateiname taugt."""
    text = text.strip().lower()
    text = text.replace("ä", "ae").replace("ö", "oe").replace("ü", "ue").replace("ß", "ss")
    text = re.sub(r"[^a-z0-9-]+", "-", text).strip("-")
    return text[:40] or "vogelhaus"


class EmpfaengerHandler(BaseHTTPRequestHandler):
    server_version = "VogelhausEmpfaenger/1.0"
    ordner = "fotos"

    # ------------------------------------------------------------------
    # Hilfsfunktionen
    # ------------------------------------------------------------------
    def sende_text(self, status: int, text: str, typ: str = "text/plain; charset=utf-8"):
        daten = text.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", typ)
        self.send_header("Content-Length", str(len(daten)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(daten)

    def sende_datei(self, pfad: str, typ: str):
        try:
            with open(pfad, "rb") as f:
                daten = f.read()
        except OSError:
            self.sende_text(404, "Nicht gefunden")
            return
        self.send_response(200)
        self.send_header("Content-Type", typ)
        self.send_header("Content-Length", str(len(daten)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(daten)

    def foto_liste(self):
        try:
            namen = [n for n in os.listdir(self.ordner) if n.lower().endswith(".jpg")]
        except FileNotFoundError:
            return []
        namen.sort(reverse=True)  # neueste zuerst (Zeit steht am Namensanfang)
        return namen

    def galerie_seite(self) -> str:
        namen = self.foto_liste()
        karten = []
        for name in namen:
            sicher = html.escape(name)
            bild = f"/fotos/{sicher}"
            karten.append(
                f'<figure class="karte">'
                f'<a href="{bild}" target="_blank"><img src="{bild}" alt="Vogelfoto {sicher}" loading="lazy"></a>'
                f'<figcaption>{sicher}</figcaption>'
                f'</figure>'
            )
        if not karten:
            inhalt = (
                '<p class="leer">Noch keine Fotos da. '
                "Schalte die Vogelhaus-Kamera ein oder warte auf ein Voegelchen. "
                "Die Seite aktualisiert sich alle 15 Sekunden von selbst.</p>"
            )
        else:
            inhalt = (
                f'<p class="anzahl">{len(namen)} Foto{"s" if len(namen) != 1 else ""} gespeichert. '
                "Die neuesten stehen oben.</p>"
                + '<section class="gitter">' + "".join(karten) + "</section>"
            )
        return f"""<!DOCTYPE html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="15">
<title>Vogelhaus-Galerie</title>
<style>
  :root {{ color-scheme: dark; }}
  * {{ box-sizing: border-box; }}
  body {{ margin: 0; padding: 24px 16px 48px; background: #101418; color: #e8eef3;
         font-family: system-ui, -apple-system, "Segoe UI", sans-serif; }}
  main {{ max-width: 1100px; margin: 0 auto; }}
  h1 {{ margin: 0 0 6px; font-size: 1.6rem; }}
  .anzahl, .leer {{ color: #9fb0bf; margin: 0 0 18px; }}
  .gitter {{ display: grid; gap: 14px; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); }}
  .karte {{ margin: 0; background: #1a2129; border: 1px solid #29323c; border-radius: 10px; overflow: hidden; }}
  .karte img {{ display: block; width: 100%; height: 170px; object-fit: cover; background: #000; }}
  .karte figcaption {{ padding: 8px 10px; font-size: 0.78rem; color: #9fb0bf; word-break: break-all; }}
</style>
</head>
<body>
<main>
  <h1>Vogelhaus-Galerie</h1>
  {inhalt}
</main>
</body>
</html>"""

    # ------------------------------------------------------------------
    # Anfragen
    # ------------------------------------------------------------------
    def do_GET(self):
        pfad = urlparse(self.path).path
        if pfad in ("/", "/galerie", "/index.html"):
            seite = self.galerie_seite()
            self.sende_text(200, seite, "text/html; charset=utf-8")
            return
        if pfad.startswith("/fotos/"):
            name = unquote(pfad[len("/fotos/"):])
            if not re.fullmatch(r"[A-Za-z0-9._-]+\.jpg", name) or ".." in name:
                self.sende_text(400, "Ungueltiger Name")
                return
            self.sende_datei(os.path.join(self.ordner, name), "image/jpeg")
            return
        if pfad == "/status":
            self.sende_text(200, f"ok, {len(self.foto_liste())} Fotos")
            return
        self.sende_text(404, "Unbekannter Pfad")

    def do_POST(self):
        teile = urlparse(self.path)
        if teile.path != "/foto":
            self.sende_text(404, "Unbekannter Pfad")
            return

        try:
            laenge = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            laenge = 0
        if laenge <= 0 or laenge > MAX_FOTO_GROESSE:
            self.sende_text(413, "Foto fehlt oder ist zu gross")
            return

        daten = self.rfile.read(laenge)
        if len(daten) != laenge or not daten.startswith(b"\xff\xd8"):
            self.sende_text(400, "Das ist kein JPEG-Foto")
            return

        parameter = parse_qs(teile.query)
        haus = sauberer_name(parameter.get("haus", ["vogelhaus"])[0])
        os.makedirs(self.ordner, exist_ok=True)

        jetzt = datetime.now()
        grundname = jetzt.strftime("%Y-%m-%d_%H-%M-%S") + f"_{haus}"
        dateiname = grundname + ".jpg"
        nummer = 2
        while os.path.exists(os.path.join(self.ordner, dateiname)):
            dateiname = f"{grundname}-{nummer}.jpg"
            nummer += 1

        with open(os.path.join(self.ordner, dateiname), "wb") as f:
            f.write(daten)

        print(f"[{jetzt.strftime('%H:%M:%S')}] Foto gespeichert: {dateiname} ({laenge} Bytes)", flush=True)
        self.sende_text(201, f"gespeichert als {dateiname}")

    def log_message(self, format, *args):
        # Standard-Logzeilen sind zu laut; wir loggen nur Fotos selbst.
        pass


def main():
    parser = argparse.ArgumentParser(description="Empfaenger fuer die Vogelhaus-Kamera")
    parser.add_argument("--host", default="0.0.0.0", help="Auf welcher Adresse lauschen (Standard: alle)")
    parser.add_argument("--port", type=int, default=8000, help="Port (Standard: 8000)")
    parser.add_argument("--ordner", default="fotos", help="Ordner fuer die Fotos (Standard: fotos)")
    args = parser.parse_args()

    os.makedirs(args.ordner, exist_ok=True)
    EmpfaengerHandler.ordner = args.ordner

    server = ThreadingHTTPServer((args.host, args.port), EmpfaengerHandler)
    print("Vogelhaus-Empfaenger laeuft.")
    print(f"  Galerie im Browser:  http://localhost:{args.port}/")
    print(f"  Fotos liegen in:     {os.path.abspath(args.ordner)}")
    print("  Beenden mit Strg+C.")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nTschuess!")
        server.server_close()


if __name__ == "__main__":
    sys.exit(main())
