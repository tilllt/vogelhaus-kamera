# PicoIDP selbst bauen und in die eigene Registry legen

Stand: 30.12.2026. Ersetzt das Hersteller-Abbild
`harbor.rand0m.me/public/picoidp` (das Register war zeitweise nicht
erreichbar) durch ein selbst gebautes Abbild in der Forgejo-Registry
`git.n0ne.de/till/picoidp`.

**Ergebnis**

| | |
|---|---|
| Quelle | `https://github.com/rmalchow/picoidp`, Tag `v0.9.4` |
| Registry | `git.n0ne.de/till/picoidp:v0.9.4`, `:latest` |
| Digest | `sha256:215fd10d864bed63a8a4bc7aa7993358ab500015c65f9160a31639abad9bcb8d` |
| Größe | 32.051.802 Bytes (distroless, Benutzer 65532) |
| Anonymer Abruf | ja (Registry-Token ohne Anmeldung, Manifest HTTP 200) |

## Was zum Bauen nötig ist

- Git, Go (≥ 1.25; hier 1.27.5), Node + npm (hier v26.15.1 / 12.2.2)
- Docker nur für den Abbild-Schritt (der Bau selbst braucht keins)
- Zugang zur Registry: `docker login git.n0ne.de -u <benutzer>` mit einem
  Forgejo-Token, das Pakete schreiben darf (Ablauf wie bei GitHub-Paketen)

## Weg A: alles auf einem Rechner mit Docker (der Weg des Projekts)

```bash
git clone --depth 1 --branch v0.9.4 https://github.com/rmalchow/picoidp.git
cd picoidp
docker login git.n0ne.de -u till            # Passwort = Forgejo-Token
REGISTRY=git.n0ne.de/till TAG=v0.9.4 PUSH=1 deploy/build.sh
```

`deploy/build.sh` aus dem Projekt macht der Reihe nach:

1. Web-Oberflächen: `cd frontend && npm ci && node_modules/.bin/ng build profile && node_modules/.bin/ng build admin`
2. Doku: `cd docs/site && npm ci && node_modules/.bin/astro build`
3. Binary: `cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags release -trimpath -ldflags="-s -w -X main.version=v0.9.4 -X main.buildDate=$(date -u +%F)" -o ../bin/idp-linux-amd64 ./cmd/idp`
4. Abbild: `docker build -f deploy/Dockerfile --target idp -t git.n0ne.de/till/picoidp:v0.9.4 .` (Baukontext ist der Repo-Ordner mit `bin/`), dann `docker push`.

Alles landet in `bin/` (Binary plus leere Ordner `runtime/data`, `runtime/config`)
und wird vom `deploy/Dockerfile` auf `gcr.io/distroless/static-debian12:nonroot`
kopiert. Ergebnis: ein Abbild von rund 32 MB.

## Weg B: getrennt bauen (so ist es hier entstanden)

Wenn der Rechner mit dem Quelltext kein Docker hat (wie der Hermes-Host):

1. Schritte 1–3 von Weg A ausführen (ohne Docker). Ergebnis prüfen:
   `ls -la bin/idp-linux-amd64` (hier 29.937.824 Bytes).
2. `deploy/Dockerfile` und `bin/` per `tar | ssh` auf einen Docker-Host bringen.
3. Dort:
   ```bash
   docker build --pull -f deploy/Dockerfile --target idp \
     -t git.n0ne.de/till/picoidp:v0.9.4 -t git.n0ne.de/till/picoidp:latest .
   docker push git.n0ne.de/till/picoidp:v0.9.4
   ```
   Schlägt der zweite Push mit einem Verbindungs-Timeout ab (bei
   `git.n0ne.de` von manchen Netzen aus beobachtet), die Marke `latest` über
   die Registry-Schnittstelle nachziehen – das Manifest von `v0.9.4` unter
   `latest` erneut `PUT`en, beide tragen denselben Digest.

## Selbsttest (belegt am 30.12.2026)

1. Binary direkt gestartet (ohne Docker), mit `IDP_BASE_URL=https://idp.localtest`
   (PicoIDP verlangt einen Domain-Namen, keine IP, und für Domains HTTPS; für
   den lokalen Test genügt `curl -H 'Host: idp.localtest'`):
   - `GET /readyz` → 200 `ok`
   - `/.well-known/openid-configuration` → `issuer`, `authorization_endpoint`,
     `token_endpoint`, `device_authorization_endpoint`
     (`/oauth2/device_authorization`), `end_session_endpoint`
     (`/oauth2/logout`), Grant-Arten inklusive
     `urn:ietf:params:oauth:grant-type:device_code`
   - `/device` → 200, `/admin/` → 303 (Weiterleitung zur Anmeldung)
2. Abbild `git.n0ne.de/till/picoidp:v0.9.4` auf `vps.n0ne.de` (Docker 29.10.1)
   gezogen und gestartet: `/readyz` 200, Discovery und `/device` 200, Logs
   zeigen die drei Anfragen.
3. Anonymer Abruf: Token ohne Anmeldung angefordert, Manifest von `v0.9.4`
   mit HTTP 200 erhalten → das Abbild ist ohne Zugangsdaten ziehbar.

## Fallen

- **Konfiguration wird streng geprüft** (gut so, aber die Meldungen kommen
  beim Start): `IDP_PASSWORD_PEPPER` mindestens 32 Byte Base64,
  `IDP_KEY_ENCRYPTION_KEY` genau 32 Byte Base64, `IDP_SMTP_URL` ohne Zugangsdaten
  nur mit `?tls=none`, `IDP_BASE_URL` mit Domain (keine IP) und HTTPS außer bei
  `localhost`.
- **`git.n0ne.de` liegt hinter dem Heimanschluss** (`home.n0ne.de`,
  5.28.94.17). Vom Containerhost `.50` aus antwortete das Register zeitweise
  nicht (Verbindungs-Timeout), während es vom Hermes-Host und vom `vps.n0ne.de`
  ging. Wer vom `.50` ziehen will, braucht entweder eine Freigabe/einen Tunnel
  dorthin oder spiegelt das Abbild zusätzlich an einen erreichbaren Ort.
- Der Bau braucht `npm ci` für `frontend/` und `docs/site/` (zusammen einige
  hundert MB `node_modules`) – auf einem Rechner mit knappem /tmp vorher
  prüfen.
- Die Upstream-Anleitung nennt `harbor.rand0m.me/public/picoidp`; die
  Versionsmarken dort sind `v0.9.2`, `v0.9.4`, `v0.9.5`. Im Projekt bleibt es
  bei `v0.9.4` (die Fassung, gegen die gebaut und geprüft wurde).
