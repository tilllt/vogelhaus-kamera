# Betriebsstapel: Vogelhaus-Server + PicoIDP + Caddy (TLS)

> Diese Instanz läuft auf dem n0ne-VPS bereits mit Traefik und Authentik: siehe [`n0ne-vps.md`](n0ne-vps.md).

Dieser Stapel bringt alles mit, was für den Betrieb nötig ist:

| Dienst | Aufgabe | Adresse |
|--------|---------|---------|
| `caddy` | HTTPS-Zertifikate (Let's Encrypt) und Weiterleitung | Ports 80/443 |
| `picoidp` | OpenID-Connect-Anmeldedienst (PicoIDP v0.9.4, selbst gebaut, `git.n0ne.de/till/picoidp`) | `https://<IDP_DOMAIN>` |
| `vogelhaus` | Galerie, Suche, BYOK-Erkennung, Foto-Upload | `https://<VOGEL_DOMAIN>` |

Beide Anwendungen sind nur im internen Docker-Netz erreichbar; nach außen ist
nur Caddy offen.

## 1. Voraussetzungen

- Ein Server mit Docker und Docker Compose, öffentlich erreichbar auf Port 80/443
- Zwei DNS-Einträge (A/AAAA) auf diesen Server: `IDP_DOMAIN` und `VOGEL_DOMAIN`
- Ein SMTP-Postfach für PicoIDP (Anmelde-Codes und Passwort-Reset)
- Abbild des Vogelhaus-Servers: entweder selbst bauen (`docker compose build`)
  oder aus einer Registry ziehen (`VOGELHAUS_TAG`)

## 2. Starten

```bash
cp .env.example .env
# .env ausfüllen (mindestens die mit :? markierten Werte)
docker compose up -d --build
docker compose ps
```

`vogelhaus` baut in der Voreinstellung aus `../server`. Wer ein fertiges
Abbild hat, trägt in `compose.yaml` statt `build:` die passende `image:`-Zeile
mit Digest ein (z. B. `ghcr.io/mekotools/vogelhaus-server@sha256:…`).

## 3. PicoIDP einrichten (einmalig)

1. `https://<IDP_DOMAIN>/admin/` öffnen und als `admin` anmelden. PicoIDP
   schickt einen Code an `IDP_BOOTSTRAP_ADMIN_EMAIL`; danach Passwort setzen.
2. Unter **Applications** einen neuen Client anlegen:
   - Name: `Vogelhaus`
   - Redirect-URI: `https://<VOGEL_DOMAIN>/auth/callback`
   - PKCE: **an** (der Server schickt S256)
   - Grant-Arten: Authorization Code **und** Gerätecode
     (`urn:ietf:params:oauth:grant-type:device_code`), damit sich der
     Samsung-Fernseher per Code anmelden kann
   - Wer darf sich anmelden: die gewünschten Gruppen/Personen
3. Client-ID und Secret in die `.env` eintragen (`OIDC_CLIENT_ID`,
   `OIDC_CLIENT_SECRET`) und den Server neu starten:

   ```bash
   docker compose up -d --no-deps vogelhaus
   ```

4. Optional: In PicoIDP eine Gruppe (z. B. `familie`) anlegen, die Personen
   dort eintragen und in der `.env` `ERLAUBTE_GRUPPEN=familie` setzen.

## 4. Kamera verbinden

In der `config.h` der ESP32-CAM (siehe `../software/esp32cam-vogelhaus`):

```c
#define EMPFAENGER_Adresse "https://<VOGEL_DOMAIN>"
#define GERAET_SCHLUESSEL  "derselbe-wert-wie-DEVICE_TOKEN"
```

Der Server nimmt Fotos unter `POST /foto?haus=<name>` entgegen
(`Content-Type: image/jpeg`, optional Kopfzeile `X-Geraet-Schluessel`).

## 4b. Fernseher

- **Samsung-TV-App:** `../tv-app/README.md` (Tizen-Web-App, bauen mit
  `./package.sh`, signieren und installieren mit Tizen Studio).
- **Ohne App:** im Fernseher-Browser `https://<VOGEL_DOMAIN>/tv` öffnen.
- Die Anmeldung am Fernseher läuft über einen Code auf `/tv/anmelden`
  (Gerätecode-Ablauf); der Client in PicoIDP braucht dafür die oben genannte
  Grant-Art.

## 5. Eigene Erkennungs-Schlüssel (BYOK)

Nach der Anmeldung unter **Verwaltung → Vogel-Erkennung** eintragen:

- **OpenAI-kompatibel:** Basis-URL, Modell und API-Schlüssel eines eigenen
  Kontos (OpenAI, OpenRouter, Mistral, Groq …)
- **iNaturalist:** Token von `https://www.inaturalist.org/users/api_token`
  (gilt 24 Stunden, danach neu eintragen)

Die Schlüssel werden mit `SESSION_SECRET` (AES-GCM) verschlüsselt in der
Datenbank abgelegt und nie im Klartext angezeigt.

## 6. Daten und Sicherung

- `picoidp_data`: Benutzer, Gruppen, Clients (`/data/idp.db`)
- `vogelhaus_data`: Fotos (`/data/fotos/`) und Datenbank (`/data/vogelhaus.db`)
- `caddy_data`: TLS-Zertifikate

Sicherung: die Volumes im laufenden Betrieb nicht einfach kopieren; für
SQLite `sqlite3 … ".backup ..."` nutzen oder den Stapel kurz stoppen und die
Volumes sichern. `IDP_PASSWORD_PEPPER`, `IDP_KEY_ENCRYPTION_KEY` und
`SESSION_SECRET` gehören mit in die Sicherung – ohne sie sind Daten bzw.
Schlüssel nicht wiederherstellbar.

## 6b. Woher das PicoIDP-Abbild kommt

Das Abbild wird nicht mehr vom Hersteller-Register (`harbor.rand0m.me`) gezogen,
sondern aus den Quellen von PicoIDP v0.9.4 selbst gebaut und in der eigenen
Forgejo-Registry abgelegt:

`git.n0ne.de/till/picoidp@sha256:215fd10d864bed63a8a4bc7aa7993358ab500015c65f9160a31639abad9bcb8d`

Der Digest ist im `compose.yaml` festgenagelt. Wie man es neu baut und
veröffentlicht: [`picoidp-selbstbau.md`](picoidp-selbstbau.md).

## 7. Update

```bash
docker compose pull
docker compose up -d
```

## Ohne eigene Domains ausprobieren

Für einen reinen Test auf `localhost` ohne TLS: `docker compose` mit
`BASE_URL=http://localhost:…` und `AUTH_DEV=1` startet den Server auch ohne
PicoIDP (nur für Tests, nie im Internet).
