# Vogelhaus-Kamera

Eine kleine Kamera fürs Vogelhaus auf Basis eines **ESP32-CAM**: Sie macht
automatisch ein Foto, wenn ein Vogel ans Futter kommt, schickt es per WLAN an
einen Computer und zeigt es dort in einer Galerie an.

Die Anleitung ist so geschrieben, dass ein Kind ab etwa 10 Jahren sie
versteht (mit einem Erwachsenen für Strom und Werkzeug):

➡️ **[ANLEITUNG.md](ANLEITUNG.md)**

## Was ist drin?

| Ordner | Inhalt |
|--------|--------|
| `ANLEITUNG.md` | Schritt-für-Schritt-Anleitung in einfacher Sprache, mit Wörterbuch, Schaltplan, Fehlersuche und Tierschutz-Hinweisen |
| `software/esp32cam-vogelhaus/` | Sketch für die Arduino IDE (ESP32-CAM „AI Thinker“ + Bewegungsmelder HC-SR501 an GPIO 13) |
| `software/empfaenger/` | Empfänger-Programm in Python (nur Standardbibliothek), speichert Fotos und zeigt eine Galerie im Browser |

## Kurzüberblick Technik

- **Hardware:** ESP32-CAM (AI Thinker), HC-SR501 PIR-Sensor, 5-V-Versorgung
- **Ablauf:** PIR löst aus → ESP32-CAM wacht aus dem Tiefschlaf auf → Foto →
  HTTP-POST an `empfaenger.py` → Galerie unter `http://<computer>:8000/`
- **Programmieren:** Arduino IDE mit dem Espressif-ESP32-Paket, Board
  „AI Thinker ESP32-CAM“, Einstellungen in `config.h` (Vorlage:
  `config.h.example`)
- **Empfänger starten:** `python3 empfaenger.py` (Optionen: `--port`, `--ordner`)

## Getestet

- `empfaenger.py` wurde mit einem echten JPEG per HTTP-POST getestet
  (Antwort 201, Datei gespeichert, Galerie zeigt das Bild).
- Der Sketch wurde mit `arduino-cli 1.6.1` gegen `esp32:esp32` 4.0.0 für das
  Board `esp32:esp32:esp32cam` übersetzt (1.205.438 Bytes, 38 % des
  Programmspeichers). Hardware-Lauf auf einem echten ESP32-CAM steht noch aus.

## Sicherheit und Natur

- Die Kamera gehört **außen** ans Vogelhaus, nie ins Nest.
- Während der Brutzeit keine Öffnungen aufmachen und die Blitzlampe aus lassen.
- Elektrik nur unter Aufsicht eines Erwachsenen; kein offenes Kabel im Regen.

## Lizenz

MIT
