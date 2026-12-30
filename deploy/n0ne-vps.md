# Betrieb auf dem n0ne-VPS: https://vogelhaus.n0ne.de

Diese Instanz läuft auf `vps.n0ne.de` (156.67.29.150) im Verzeichnis
`/opt/container/vogelhaus`. TLS und Weiterleitung machen das Traefik dort
(Zertifikat über `myresolver`), die Anmeldung läuft über **Authentik**
(`auth.n0ne.de`).

## Aufbau

| Teil | Ort / Wert |
|------|------------|
| Stapel | `/opt/container/vogelhaus/compose.yml` (Container `vogelhaus`, Netz `traefik-proxy`) |
| Quelltext | `/opt/container/vogelhaus/src` (Klon von `https://git.n0ne.de/till/vogelhaus-kamera.git`) |
| Abbild | `vogelhaus-server:local` (auf dem VPS gebaut) |
| Daten | `/opt/container/vogelhaus/data` → `/data` (Fotos + `vogelhaus.db`, Besitzer 65532) |
| Einstellungen | `/opt/container/vogelhaus/.env` (Rechte 600; **Geheimnisse**, nicht ins Repo) |
| DNS | `vogelhaus.n0ne.de` zeigt auf 156.67.29.150 (Wildcard `*.n0ne.de`) |
| TLS | Let's Encrypt über Traefik-Labels (`certresolver=myresolver`) |

## Anmeldung (Authentik)

- Provider **Vogelhaus** (OAuth2/OIDC, vertraulicher Client, Issuer-Modus
  `per_provider`), Anwendung **vogelhaus**.
- Issuer: `https://auth.n0ne.de/application/o/vogelhaus/` (mit Schrägstrich am
  Ende – der Server lässt ihn jetzt stehen, `go-oidc` prüft ihn exakt).
- Redirect-URI: `https://vogelhaus.n0ne.de/auth/callback`, PKCE S256.
- Erlaubte Grant-Arten: Authorization Code, Refresh Token und **Gerätecode**
  (`urn:ietf:params:oauth:grant-type:device_code`) für die TV-Anmeldung.
- Zugriff auf die Anwendung ist per Bindung auf das Konto `till` begrenzt;
  weitere Personen in Authentik unter *Applications → Vogelhaus → Bindings* als
  zusätzliche Benutzer freigeben.
- In der `.env`: `ADMIN_EMAILS` enthält die Adresse des Betreibers.

## Umgebungsvariablen (in `.env`, Auszug)

```
BASE_URL=https://vogelhaus.n0ne.de
OIDC_ISSUER=https://auth.n0ne.de/application/o/vogelhaus/
OIDC_CLIENT_ID=…
OIDC_CLIENT_SECRET=…
ADMIN_EMAILS=…
DEVICE_TOKEN=…          # Schlüssel der Kamera (X-Geraet-Schluessel)
SESSION_SECRET=…        # verschlüsselt BYOK-Schlüssel und signiert Cookies
```

Die Kamera braucht `EMPFAENGER_Adresse = "https://vogelhaus.n0ne.de"` und als
`GERAET_SCHLUESSEL` denselben Wert wie `DEVICE_TOKEN` (aus der `.env` auf dem
VPS auslesen, nicht in Doku/Chat schreiben). Ohne Schlüssel lehnt der Server
Uploads mit `401` ab.

## Bauen, Starten, Prüfen

```bash
cd /opt/container/vogelhaus
docker compose build          # baut aus ./src/server
docker compose up -d
docker compose ps
docker logs --tail 20 vogelhaus
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' https://vogelhaus.n0ne.de/
```

Erwartet: `/` leitet auf `/anmelden` → `auth.n0ne.de`, `/healthz` = 200,
`/flasher` leitet auf `/static/flasher/`, `/tv/anmelden` = 200.

## Aktualisieren

```bash
cd /opt/container/vogelhaus/src && git pull
cd .. && docker compose up -d --build
```

## Erprobt (2026-12-30)

- Container `running healthy`, 0 Neustarts, ca. 9 MB Speicher (Limit 256 MB).
- TLS-Zertifikat Let's Encrypt für `vogelhaus.n0ne.de` ausgestellt.
- `/anmelden` → Authentik-Autorisierung (302 in den Anmelde-Flow).
- TV-Gerätecode: `POST /tv/anmelden/start` liefert Code und
  `https://auth.n0ne.de/device` (Gerät grant in Authentik funktioniert).
- Upload ohne Geräteschlüssel: `401 Geraeteschluessel fehlt oder ist falsch`.
- Offen: vollständiger Login mit einem echten Konto (Passwort nötig) und
  erster Foto-Upload von der Kamera.
