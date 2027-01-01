# Vogelhaus-Kamera

Eine kleine Kamera fürs Vogelhaus auf Basis eines **ESP32-CAM**: Sie macht
automatisch ein Foto, wenn ein Vogel ans Futter kommt, schickt es per WLAN an
einen Server und zeigt es dort in einer durchsuchbaren Galerie an.

Die Anleitung ist so geschrieben, dass ein Kind ab etwa 10 Jahren sie
versteht (mit einem Erwachsenen für Strom und Werkzeug):

➡️ **[ANLEITUNG.md](ANLEITUNG.md)**

➡️ **Webflasher (im Browser aufspielen, ohne Arduino):** Das Repo bringt den Webflasher mit. Nach dem Forken und einem Push auf `main` veröffentlicht `.github/workflows/pages.yml` die Seite automatisch unter `https://<DEIN-GITHUB-NAME>.github.io/<repo>/` (GitHub Pages muss im Repo auf „GitHub Actions“ stehen). Alternativ liefert der Go-Server dieselbe Seite unter `https://<dein-server>/flasher`. Der ESP32-CAM hat keine USB-Buchse – zum Aufspielen braucht man den Steckadapter **ESP32-CAM-MB** oder einen **USB-Seriell-Wandler** (Verdrahtung und IO0–GND-Brücke in der Anleitung, Kapitel 2d).

➡️ **Selbst betreiben:** Das Projekt ist eine Vorlage zum Forken: Firmware bauen, Webflasher über GitHub Pages, Server per Docker oder Ein-Klick-Hoster – alle persönlichen Angaben (WLAN, Server, Schlüssel) trägst du nur in deiner eigenen Installation ein, nicht im Repo.

## Was ist drin?

| Ordner | Inhalt |
|--------|--------|
| `ANLEITUNG.md` | Schritt-für-Schritt-Anleitung in einfacher Sprache, mit Wörterbuch, Schaltplan, Fehlersuche und Tierschutz-Hinweisen |
| `software/esp32cam-vogelhaus/` | Sketch für die Arduino IDE (ESP32-CAM „AI Thinker“ + Bewegungsmelder HC-SR501 an GPIO 13; geht auch **ohne** Sensor mit Zeitauslöser `PIR_VORHANDEN 0` oder mit Kamera-Bewegungssuche `KAMERA_BEWEGUNG 1` im Dauerbetrieb) |
| `software/empfaenger/` | Kleiner Python-Empfänger für den Einstieg (nur Standardbibliothek, eine Galerie-Seite) |
| `server/` | **Vollständiger Server in Go**: Galerie, Suche, Vogel-Erkennung per BYOK, OIDC-Anmeldung, TV-Ansicht (`/tv`), **Webflasher** (`/flasher`) mit eingebetteter Firmware, **OTA-Auslieferung** (`/firmware/latest`, `/firmware/vogelhaus.bin`), Dockerfile |
| `tv-app/` | **App für Samsung Smart TV** (Tizen-Web-App): fragt die Server-Adresse ab und öffnet die TV-Ansicht; Anleitung zum Bauen/Signieren |
| `deploy/` | **Betriebsstapel** (Docker Compose) mit PicoIDP (OpenID Connect), Vogelhaus-Server und Caddy für HTTPS; [`deploy/hoster.md`](deploy/hoster.md) beschreibt Ein-Klick-Hoster ohne eigenen Server |
| `docs/VOGELERKENNUNG.md` | Geprüfte Dienste zur Vogelbestimmung und wie BYOK funktioniert |
| `server/static/flasher/` | Webflasher-Seite (`/flasher`), `manifest.json`, Firmware-Teile für esp-web-tools und `firmware/latest.json` (Version, Größe, SHA-256) für OTA; baut `software/esp32cam-vogelhaus/webflasher-bauen.sh` |
| `.github/workflows/pages.yml` | veröffentlicht `server/static/flasher/` als GitHub-Pages-Seite (Firmware + Webflasher) |

## Zwei Wege

**Einfach (für Kinder, ein Computer im WLAN):** Der Python-Empfänger aus
`software/empfaenger/` genügt für den Anfang.

**Richtig (für den Dauerbetrieb im Internet):** Der Go-Server aus `server/`
mit Anmeldung über **PicoIDP**, durchsuchbarer Galerie und optionaler
Vogel-Erkennung über einen eigenen API-Schlüssel:

```
ESP32-CAM ──POST /foto──▶ vogelhaus-Server (Go) ──▶ Galerie / Suche
                                   │
                                   ├──▶ BYOK: OpenAI-kompatibel oder iNaturalist
                                   └──▶ Anmeldung über PicoIDP (OIDC)
```

Start mit dem Betriebsstapel (eigener VPS): [`deploy/README.md`](deploy/README.md)
Technik und Schnittstellen des Servers: [`server/README.md`](server/README.md)

## Server ohne eigenen Server (Ein-Klick-Hoster)

Du brauchst keinen VPS und kein Docker-Wissen: Diese Hoster verbinden sich mit
deinem GitHub-Repo, bauen `server/Dockerfile` und geben dir eine HTTPS-Adresse.
Wichtig ist überall ein **persistentes Volume auf `/data`** (sonst sind Fotos
und Datenbank nach jedem Deploy weg) und ein **OIDC-Anmeldedienst** (z. B.
PicoIDP als zweiter Dienst). Details, Umgebungsvariablen und Stolperfallen:
[`deploy/hoster.md`](deploy/hoster.md).

| Hoster | In Kurzform | Persistenter Speicher |
|--------|-------------|-----------------------|
| **Render** | Blueprint [`render.yaml`](render.yaml) liegt im Repo: „New → Blueprint“ mit deinem Fork | Disk `/data` (nur bezahlte Instanzen) |
| **Railway** | Repo verbinden, Root Directory `server`, Dockerfile wird erkannt | Volume `/data`, `RAILWAY_RUN_UID=0` setzen |
| **Northflank** | Git-Repo als Service, Build mit `server/Dockerfile` | Persistent Volume `/data` |
| **Koyeb** | „Deploy from GitHub“, Dockerfile | Volume `/data` (Public Preview, Backup mitnehmen) |

Für alle gilt: Preise und Freikontingente ändern sich (Links in
[`deploy/hoster.md`](deploy/hoster.md)); „Free“ heißt oft Schlafmodus oder kein
persistenter Speicher. Ein eigener kleiner VPS mit
[`deploy/compose.yaml`](deploy/compose.yaml) ist die andere Option.

## Kurzüberblick Technik

- **Hardware:** ESP32-CAM (AI Thinker), HC-SR501 PIR-Sensor (optional – ohne ihn nimmt der Sketch per Zeitauslöser auf, oder sucht selbst per Bildvergleich im Dauerbetrieb mit USB-Strom), 5-V-Versorgung
- **Ablauf:** PIR löst aus → ESP32-CAM wacht aus dem Tiefschlaf auf → Foto →
  HTTP-POST an den Server → Galerie
- **Programmieren:** Entweder Arduino IDE mit dem Espressif-ESP32-Paket, Board
  „AI Thinker ESP32-CAM“, Einstellungen in `config.h` (Vorlage:
  `config.h.example`) – oder ohne Arduino-Programm direkt im Browser über
  `https://<server>/flasher` (Chrome/Edge, esp-web-tools).
- **Einrichten (WLAN-Konfigurator in der Kamera):** Beim ersten Start oder
  wenn das WLAN nicht klappt, öffnet die Kamera das WLAN `Vogelhaus-Setup`.
  Unter `http://192.168.4.1` stehen WLAN, Server-Adresse, Vogelhaus-Name,
  Geräteschlüssel und Auslöser-Modus (Zeit / PIR / Kamera) zur Auswahl;
  gespeichert wird im NVS der Kamera, ein Neubespielen ist nicht nötig.
  Das gespeicherte WLAN ist in der Liste vorausgewählt (sonst im Hand-Feld),
  „Passwort anzeigen“ macht das Getippte sichtbar, und klappt die Verbindung
  mit dem gespeicherten WLAN nicht, nennt die Seite es oben noch einmal.
  Im Webflasher ist das der Standard in Schritt 2 (Felder leer lassen = nur Firmware aufspielen, Einrichtung später über Vogelhaus-Setup): Ein Schalter wählt zwischen **Firmware neu aufspielen** (Angaben werden nach dem Flashen automatisch über USB nachgeschickt, sobald die Kamera neu gestartet ist) und **Nur Einstellungen senden** (für bereits geflashte Kameras; die Seite prüft vorher per `VH-INFO`, ob die Firmware das Protokoll `>= 2` kann, und lehnt zu alte Firmware ab). Der Hauptknopf ist in beiden Modi derselbe. Protokoll: `VH-SCAN` liefert die WLAN-Liste, `VH-INFO` meldet Version + Protokoll, `VH-SSID`/`VH-PASS`/`VH-URL`/`VH-KEY`/`VH-MODUS`/`VH-MIN`/`VH-SET` speichern, Antwort `VH-OK`. Danach meldet die Kamera ihre WLAN-Adresse
  (`VH-IP`) und bleibt 3 Minuten lang konfigurierbar („Dieses Gerät
  besuchen“). Später öffnet Webflasher-Schritt 3 die Konfiguration
  erneut (Serialbefehl `VH-KONFIG`, beim Start 2 s abgehört; dann wieder
  3 Minuten offen). Im Modus Kamera-Bewegung läuft die Einrichtungsseite
  dauerhaft auf der WLAN-IP. Auf der Einrichtungsseite und unter `/live`
  gibt es ein Live-Bild (`/live.jpg`, alle 0,7 s neu; Kamera startet beim
  ersten Aufruf). Im Zeit-/PIR-Modus gibt es sonst keine Webseite – die
  Kamera sendet ihr Foto und schläft.
- **OTA (Firmware ohne Kabel):** Partitionsschema `min_spiffs` (zwei
  App-Plätze `ota_0`/`ota_1`). Neue Firmware liegt auf deiner GitHub-Pages-Seite
  (`https://<DEIN-GITHUB-NAME>.github.io/<repo>/firmware/latest.json` + `.bin`);
  klappt das nicht, fragt die Kamera `<Server>/firmware/latest.json` (beide
  Endpunkte liefert der Go-Server ebenfalls aus). Die Pages-Adresse trägt
  `webflasher-bauen.sh` automatisch aus deinem GitHub-Remote als `OTA_ADRESSE`
  in die Firmware ein (oder du setzt `OTA_ADRESSE` selbst in `config.h` /
  Umgebung). Beim Start (im Dauerbetrieb alle 6 Stunden) vergleicht sie die
  Version mit `FIRMWARE_VERSION`, lädt das Abbild, prüft Größe und SHA-256 und
  schaltet erst dann um; im `Vogelhaus-Setup` gibt es zusätzlich einen
  Datei-Upload. Die Version wird im Sketch hochgezählt,
  `webflasher-bauen.sh` schreibt `latest.json` passend zum Abbild; der
  GitHub-Pages-Workflow veröffentlicht beides mit.
- **Python-Empfänger starten:** `python3 empfaenger.py` (Optionen: `--port`, `--ordner`)
- **Go-Server:** `go test ./...`, Docker: `docker build -t vogelhaus-server ./server`
- **OIDC:** z. B. PicoIDP im Compose-Stapel (`harbor.rand0m.me/public/picoidp`, Doku: <https://github.com/rmalchow/picoidp>) oder ein anderer OpenID-Connect-Anbieter mit Authorization Code + PKCE und Gerätecode-Grant; Redirect-URI `<BASE_URL>/auth/callback`

## Getestet

- `empfaenger.py` wurde mit einem echten JPEG per HTTP-POST getestet
  (Antwort 201, Datei gespeichert, Galerie zeigt das Bild).
- Der Sketch (Einrichtungsseite im NVS, OTA, Partitionsschema `min_spiffs`)
  wurde mit `arduino-cli 1.6.1` gegen `esp32:esp32` 4.0.0 für das Board
  `esp32:esp32:esp32cam` übersetzt (wird mit jedem Build aktualisiert, ca. 64 % von 1.966.080).
  Webflasher-Dateien und `latest.json` (Version und SHA-256 werden beim Build geschrieben)
  entstehen aus demselben Lauf; `go vet` und `go test ./...` (inkl.
  OTA-Endpunkte: Größe und SHA-256 des Abbilds geprüft) sind grün.
- Hardware: Ein erster Webflasher-Lauf auf einem echten ESP32-CAM startete
  die Firmware (Kamera-Initialisierung und WLAN-Versuch im Log), die
  Einrichtung per `Vogelhaus-Setup` und ein OTA-Durchlauf auf dem Gerät
  stehen noch aus.
- Webflasher im Browser geprüft: `/flasher` leitet auf `/static/flasher/`,
  `esp-web-install-button` (esp-web-tools 10.5.2 vom CDN) ist geladen und
  zeigt „Connect“, `manifest.json` (ESP32, vier Teile mit Offsets 0x1000,
  0x8000, 0xe000, 0x10000) und alle vier Firmware-Dateien kommen mit 200 an.
  Belegt per `go test` (TestWebflasher) und Browser.
- Der Go-Server hat Tests (`go test ./...`): Upload, Suche, verschlüsselte
  BYOK-Ablage, Erkennung gegen nachgebaute Anbieter, vollständiger
  OIDC-Anmeldeweg mit State/Nonce/PKCE, Gruppenbeschränkung, CSRF, Abmeldung.
- TV-Ansicht `/tv` im Browser bei 1920 × 1080 geprüft: 6 Kacheln, Fokus mit
  Pfeiltasten, OK öffnet die Großansicht, ◀ ▶ blättert, Zurück schließt;
  TV-App-Startseite (Adressprüfung, Speichern, Weiterleitung auf `/tv`) im
  Browser durchgespielt; `tv-app/*.wgt` baut sauber (unsigniert).
- Docker-Abbild des Servers wurde auf dem Containerhost gebaut (distroless,
  16,7 MB) und als Container geprüft: `/healthz`, Upload per curl, Galerie,
  JSON-Schnittstelle und Selbstprüfung (`--healthcheck`) liefen durch.
- `deploy/compose.yaml` besteht `docker compose config -q`, das `Caddyfile`
  besteht `caddy validate`. Die OIDC-Endpunkte (Discovery und `/device`) wurden
  gegen eine echte PicoIDP-Instanz geprüft; der komplette Anmeldeweg im
  Compose-Stapel ist per Testanbieter in `go test` belegt.
- Die Ein-Klick-Hoster in [`deploy/hoster.md`](deploy/hoster.md) sind
  Anleitungen auf Basis der Anbieter-Dokumentation; die Blueprint-Datei
  `render.yaml` ist nicht gegen ein Render-Konto getestet.

## Sicherheit und Natur

- Die Kamera gehört **außen** ans Vogelhaus, nie ins Nest.
- Während der Brutzeit keine Öffnungen aufmachen und die Blitzlampe aus lassen.
- Elektrik nur unter Aufsicht eines Erwachsenen; kein offenes Kabel im Regen.
- Für den Betrieb im Internet: `DEVICE_TOKEN` setzen und Anmeldung über PicoIDP
  einschalten; `AUTH_DEV=1` ist nur für lokale Tests.

## Lizenz

MIT
