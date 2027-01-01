# Vogelhaus-Server (Go)

Serverkomponente zum Vogelhaus-Projekt: nimmt die Fotos der ESP32-CAM an,
zeigt sie in einer durchsuchbaren Galerie und lässt Vogelarten per
**eigenem** API-Schlüssel (BYOK) bestimmen. Anmeldung läuft über
**OpenID Connect** (PicoIDP, siehe `../deploy/`).

- ein einzelnes Go-Programm, keine Pflicht-Abhängigkeiten außer SQLite
- Vorlagen und CSS sind ins Programm eingebettet (`embed`)
- Daten: `/data/fotos/*.jpg` und `/data/vogelhaus.db` (SQLite)

## Schnellstart zum Ausprobieren (ohne Anmeldung)

```bash
cd server
AUTH_DEV=1 DATEN_ORDNER=./data ADRESSE=:8090 go run .
```

- Galerie: <http://localhost:8090/>
- Verwaltung (BYOK): <http://localhost:8090/verwaltung>
- Foto hochladen (wie die Kamera):

  ```bash
  curl -X POST --data-binary @foto.jpg -H 'Content-Type: image/jpeg' \
    'http://localhost:8090/foto?haus=gartenhaus'
  ```

`AUTH_DEV=1` schaltet die Anmeldung ab und ist **nur** für lokale Tests
gedacht (im Container nie nach außen öffnen).

## Betrieb (richtig)

Siehe `../deploy/README.md`. Kurzfassung der Umgebungsvariablen:

| Variable | Pflicht | Bedeutung |
|----------|---------|-----------|
| `BASE_URL` | ja | öffentliche Adresse, z. B. `https://vogelhaus.example.com`; bei Render/Railway/Koyeb auch automatisch aus `RENDER_EXTERNAL_URL`, `RAILWAY_PUBLIC_DOMAIN` bzw. `KOYEB_PUBLIC_DOMAIN` |
| `ADRESSE` | nein | Lauschadresse, Standard `:8090`; ohne Angabe wird `PORT` des Hosters benutzt |
| `DATEN_ORDNER` | nein | Datenverzeichnis, Standard `./data` |
| `SESSION_SECRET` | ja | ≥ 32 Zeichen; verschlüsselt BYOK-Schlüssel und signiert Cookies |
| `OIDC_ISSUER` | ja | z. B. `https://idp.example.com` (PicoIDP ohne Pfadzusatz) |
| `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | ja | Client aus PicoIDP |
| `OIDC_SCOPES` | nein | Standard `openid profile email` |
| `ERLAUBTE_GRUPPEN` | nein | kommagetrennt; leere Liste = alle angemeldeten Konten |
| `ADMIN_GRUPPEN` / `ADMIN_EMAILS` | nein | leere Listen = jede angemeldete Person darf verwalten |
| `DEVICE_TOKEN` | nein | Schlüssel der Kamera (`X-Geraet-Schluessel`); leer = Upload offen |
| `OPENAI_API_KEY` / `OPENAI_BASIS_URL` / `OPENAI_MODELL` | nein | BYOK-Ausgangswerte aus der Umgebung |
| `INATURALIST_TOKEN` | nein | BYOK-Ausgangswert für iNaturalist |
| `INATURALIST_BASIS_URL` | nein | nur für Tests (Standard `https://api.inaturalist.org`) |
| `AUTH_DEV` | nein | `1` = Anmeldung aus (nur Tests) |

## Wege und Schnittstellen

| Methode & Pfad | Zugang | Zweck |
|----------------|--------|-------|
| `POST /foto?haus=<name>` | Gerätetoken (wenn gesetzt) | JPEG-Upload (`Content-Type: image/jpeg`, max. 10 MB); Antwort `201` |
| `GET /` | angemeldet | Galerie mit Suchfeld, Datum von/bis, Haus, Status, Blättern |
| `GET /tv` | angemeldet | TV-Ansicht: große Kacheln, Steuerkreuz/OK/Zurück, Filterleiste, aktualisiert alle 60 s von selbst |
| `GET /tv/anmelden`, `POST /tv/anmelden/start`, `GET /tv/anmelden/status` | — | Code-Anmeldung für Fernseher (OAuth-Gerätecode, RFC 8628): Code anzeigen, auf Bestätigung warten, Sitzung setzen |
| `GET /foto/{id}` | angemeldet | Einzelfoto, Art eintragen/bestätigen, Notiz, neu erkennen, löschen (Admin) |
| `GET /bild/{id}` | angemeldet | das JPEG |
| `GET /api/fotos?q=&von=&bis=&haus=&status=&seite=&pro_seite=` | angemeldet | Liste als JSON (max. 200 pro Seite) |
| `GET /verwaltung` | Admin | BYOK-Schlüssel, Verbindungstest, Gerätezugang |
| `POST /verwaltung/erkennung` | Admin + CSRF | Einstellungen und Schlüssel speichern |
| `POST /verwaltung/erkennung/test` | Admin + CSRF | Testbild an den aktiven Dienst |
| `GET /anmelden`, `GET /auth/callback`, `POST /abmelden` | — | OIDC-Anmeldung (Code + PKCE S256) und Abmeldung |
| `GET /healthz` | — | Lebenszeichen (DB erreichbar) |
| `GET /flasher` → `/static/flasher/` | frei | Webflasher-Seite für den ESP32-CAM (Chrome/Edge; Firmware-Teile unter `firmware/`, `manifest.json`) |
| `GET /firmware/latest` bzw. `/firmware/latest.json` | frei | OTA-Auskunft für die Kamera: `{"version","file","sha256","size"}` (aus `static/flasher/firmware/latest.json`, `Cache-Control: no-store`) |
| `GET /firmware/vogelhaus.bin` | frei | aktuelles Firmware-Abbild für OTA (dasselbe wie im Webflasher) |
| `GET /static/...` | frei | CSS, Skripte, Webflasher und Firmware-Teile (eingebettet, keine Zugangsdaten) |

Suche: mehrere Wörter werden UND-verknüpft und suchen in Art,
wissenschaftlichem Namen, Haus, Notiz und Dateiname (Groß-/Kleinschreibung
egal). Dazu die Filter `von`/`bis` (Datum), `haus` und `status`
(`offen`, `vorschlag`, `bestaetigt`, `ohne_treffer`, `fehler`,
`kein_anbieter`).

## Vogel-Erkennung mit eigenem Schlüssel (BYOK)

Zwei Dienste sind eingebaut; umschaltbar in der Verwaltung:

1. **OpenAI-kompatibel** – `POST {Basis-URL}/chat/completions` mit einem
   Bild als Data-URL; funktioniert mit OpenAI, OpenRouter, Mistral, Groq und
   jedem anderen kompatiblen Anbieter. Einstellbar: Basis-URL, Modell,
   API-Schlüssel.
2. **iNaturalist Computer Vision** – `POST /v1/computervision/score_image`
   (multipart, Feld `image`) mit einem eigenen API-Token. Der Token kommt von
   <https://www.inaturalist.org/users/api_token> (anmelden, kopieren) und gilt
   24 Stunden; danach in der Verwaltung erneuern. Der Token wird als
   `Authorization: Bearer …` geschickt.

**Wie BYOK gespeichert wird**

- Schlüssel stehen verschlüsselt (AES-256-GCM, Schlüssel aus `SESSION_SECRET`
  abgeleitet) in der Tabelle `einstellungen`; die Oberfläche zeigt nur die
  letzten vier Zeichen.
- Alternativ kommen Ausgangswerte aus der Umgebung (`OPENAI_API_KEY` usw.);
  ein in der Verwaltung gespeicherter Wert hat Vorrang.
- Ein Foto wird nach dem Hochladen in die Warteschlange gelegt und im
  Hintergrund erkannt; Fehler landen sichtbar am Foto (`art_fehler`) und in
  der Verwaltung. Ohne eingerichteten Dienst bleibt das Foto `offen`.

Was die Dienste können, was sie kosten und welche Alternativen geprüft wurden:
`../docs/VOGELERKENNUNG.md`.

## Sicherheit

- OIDC Authorization Code mit PKCE (S256), State- und Nonce-Prüfung,
  ID-Token-Signaturprüfung gegen die JWKS des Anbieters.
- Sitzungen als Zufallstoken im Cookie (`HttpOnly`, `SameSite=Lax`, `Secure`
  bei HTTPS), in SQLite nur als SHA-256-Hash; Ablauf nach 14 Tagen.
- Optionale Gruppenbeschränkung über den `groups`-Anspruch
  (`ERLAUBTE_GRUPPEN`), Verwaltung über `ADMIN_GRUPPEN`/`ADMIN_EMAILS`.
- CSRF-Schutz für alle Formulare (Sitzungs-Token + `Sec-Fetch-Site`-Prüfung).
- Abmeldung löscht die Sitzung und leitet, wenn der Anbieter es anbietet, an
  dessen `end_session_endpoint` weiter.
- Fernseher melden sich per Gerätecode an (`/tv/anmelden`): der Server holt
  sich beim Anbieter Code und Abfrageintervall (`device_authorization_endpoint`),
  die Warte-Seite fragt gebündelt nach (Intervall wird eingehalten, `slow_down`
  verlängert es), und bei Erfolg wird dieselbe Sitzung wie beim Browser-Login
  angelegt. Voraussetzung: der OIDC-Client darf
  `urn:ietf:params:oauth:grant-type:device_code`.
- Upload nur mit gültigem Gerätetoken (wenn `DEVICE_TOKEN` gesetzt), JPEG-Prüfung
  anhand der Magic Bytes, Größenbegrenzung 10 MB.
- Sicherheitskopfzeilen, keine externen Ressourcen in den Seiten.

## Tests

```bash
cd server
go test ./...
```

Abgedeckt: Gerätetoken und Upload, Galerie/Suche/API, verschlüsselte
BYOK-Ablage, Erkennung gegen nachgebaute OpenAI- und iNaturalist-Server
(inkl. Fehlerfall), vollständiger OIDC-Anmeldeweg mit State/Nonce/PKCE gegen
einen Test-Anbieter, Gruppenverbot, CSRF und Abmeldung, TV-Ansicht und
Gerätecode-Anmeldung (Intervall, Bestätigung, Ablehnung).

## Docker

```bash
docker build -t vogelhaus-server ./server
docker run --rm -p 8090:8090 -e AUTH_DEV=1 -v vogelhaus-data:/data vogelhaus-server
```

Abbild: `golang:1.27-alpine` als Bauumgebung, danach
`gcr.io/distroless/static-debian12:nonroot` (kein CGO, nur die eine Datei).
Der Container läuft als Benutzer 65532; ein Bind-Mount für `/data` muss ihm
gehören (`chown -R 65532:65532 ./data`). `HEALTHCHECK` ruft
`/vogelhausd --healthcheck` auf.
