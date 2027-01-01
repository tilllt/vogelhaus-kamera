# Server ohne eigenen Server: Ein-Klick-Hoster

Wer keinen VPS mag, kann den Go-Server (`server/`, Dockerfile enthalten) bei
einem Container-Hoster aus dem GitHub-Repo bauen und laufen lassen. Die vier
naheliegenden Dienste sind **Render**, **Railway**, **Northflank** und
**Koyeb**. Alle verbinden sich mit deinem GitHub-Repo, bauen das Dockerfile und
geben dir eine HTTPS-Adresse.

## Was du bei jedem Hoster brauchst

1. **Fork dieses Repos auf GitHub** (oder ein eigenes Repo mit dem Inhalt).
2. **Dockerfile-Pfad** `server/Dockerfile`, Baukontext `server/` (bei Hoster
   „Root Directory“ bzw. „Build Context“ = `server`).
3. **Persistenten Speicher** (Disk/Volume) auf **`/data`** anhängen. Ohne ihn
   sind Fotos, Datenbank und die verschlüsselten BYOK-Schlüssel nach jedem
   Deploy weg. Der Server schreibt `DATEN_ORDNER=/data` in den Volume.
4. **Umgebungsvariablen** (Secrets):
   - `SESSION_SECRET` – mindestens 32 Zeichen, z. B. `openssl rand -base64 32`
   - `DEVICE_TOKEN` – Geräteschlüssel für die ESP32-CAM
   - `BASE_URL` – die öffentliche HTTPS-Adresse der App (bei Render/Railway/
     Koyeb erkennt der Server sie oft auch selbst; besser explizit setzen)
   - `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` – siehe unten
   - `ADRESSE` nur setzen, wenn der Hoster keinen `PORT` vorgibt (der Server
     nimmt sonst `:8090`).
5. **Anmeldung (OIDC):** Der Server braucht einen OpenID-Connect-Anbieter mit
   Authorization Code + PKCE **und** Gerätecode-Ablauf (für den Fernseher).
   Am einfachsten läuft PicoIDP (`harbor.rand0m.me/public/picoidp:latest`) als
   zweiter Dienst beim selben Hoster mit eigener Domain und `/data`-Volume.
   Alternativ geht jeder andere passende Anbieter (z. B. Authentik, Keycloak).
   Redirect-URI im Anbieter: `https://<deine-app-adresse>/auth/callback`.
   `AUTH_DEV=1` ist nur für lokale Tests gedacht, nie fürs Internet.
6. **Kamera:** In der Einrichtung (`Vogelhaus-Setup` oder Webflasher Schritt 2) als
   Server-Adresse `https://<deine-app-adresse>` und als Geräteschlüssel den
   Wert von `DEVICE_TOKEN` eintragen.

## Die vier Kandidaten

| Hoster | Wie es läuft | Persistenter Speicher | Zu wissen |
|--------|--------------|-----------------------|-----------|
| **Render** | Blueprint `render.yaml` im Repo oder „New → Web Service“ mit Docker | Disk mounten (z. B. `/data`, 1 GB) | Disks gibt es nur bei bezahlten Instanzen, nicht im Free-Tarif ([Disks](https://render.com/docs/disks), [Blueprint](https://render.com/docs/blueprint-spec)) |
| **Railway** | „New Project → Deploy from GitHub“, Root Directory `server`; Dockerfile wird automatisch erkannt | Volume auf `/data` | Auf dem Volume läuft der Container als root: `RAILWAY_RUN_UID=0` setzen, weil das Image mit UID 65532 läuft ([Volumes](https://docs.railway.com/volumes), [Services](https://docs.railway.com/services)) |
| **Northflank** | Projekt → Service aus Git-Repo, Build mit Dockerfile (`server/Dockerfile`) | Persistent Volume auf `/data` | Kleiner Sandbox-Tarif für Hobby-Projekte; Volumes und Ports in der Dienstkonfiguration ([Preise](https://northflank.com/pricing), [Doku](https://northflank.com/docs)) |
| **Koyeb** | „Deploy from GitHub“, Dockerfile | Volume auf `/data` | Volumes sind Public Preview (Regionen Frankfurt/Washington, 1–10 GB) und ausdrücklich nur mit Backup geeignet ([Volumes](https://www.koyeb.com/docs/reference/volumes)) |

Preise und Freikontingente ändern sich – bitte die verlinkten Anbieterseiten
prüfen. Für alle gilt: „Free“ heißt oft Schlafmodus oder kein persistenter
Speicher; für Dauerbetrieb mit Galerie lohnt der kleinste bezahlte Tarif.

### Render (Blueprint)

Im Repo liegt eine `render.yaml` mit Dockerfile `server/Dockerfile`,
Healthcheck `/healthz`, Disk `/data` (1 GB) und den nötigen Variablen. Nach dem
Forken in Render **New → Blueprint** wählen, das Repo auswählen und die
abgefragten Werte (`BASE_URL`, `OIDC_*`) eintragen. Render setzt den Port auf
10000 – `render.yaml` gibt `ADRESSE=:10000` vor.

### Railway

1. Projekt anlegen → **Deploy from GitHub repo** → dein Fork.
2. Beim Service unter **Settings**: Root Directory `server`.
3. **Variables**: `RAILWAY_RUN_UID=0`, `BASE_URL=https://<deine-domain>`,
   `SESSION_SECRET`, `DEVICE_TOKEN`, `OIDC_*`, `DATEN_ORDNER=/data`.
4. **Volumes**: Volume anlegen und bei **Mount Path** `/data` eintragen.
5. Netzwerk → **Generate Domain** und diese Adresse als `BASE_URL` eintragen.

### Northflank

1. Projekt und Umgebung anlegen, **Create Service → Build from Git**.
2. Repo verbinden; Build mit Dockerfile, Build-Kontext `server`
   (`dockerfilePath: server/Dockerfile`).
3. **Add Volume**, Mount `/data`; Port `8090` (oder `PORT` nutzen und `ADRESSE`
   leer lassen) öffentlich machen.
4. Variablen wie oben setzen; HTTPS-Domain von Northflank als `BASE_URL`.

### Koyeb

1. **Create Service → Git** bzw. „Deploy from GitHub“.
2. Builder: Dockerfile, Work Directory `server`.
3. Volume erstellen (Region Frankfurt empfohlen) und beim Service auf `/data`
   mounten.
4. Umgebungsvariablen setzen; Koyeb vergibt HTTPS-Domain, diese als `BASE_URL`.

## Wenn es nicht klappt

- **502 / „Port nicht erkannt“**: der Server muss auf `0.0.0.0` lauschen und den
  vom Hoster gesetzten `PORT` verwenden (passiert automatisch, wenn `ADRESSE`
  leer bleibt) oder ihr setzt `ADRESSE=:10000`/`:8090` passend zur
  Port-Erkennung des Hosters.
- **Nach Deploy alles leer**: Disk/Volume fehlt oder ist nicht auf `/data`
  gemountet.
- **Anmeldung schlägt fehl**: `BASE_URL` muss exakt die öffentliche
  `https://…`-Adresse sein, und die Redirect-URI im OIDC-Anbieter muss
  `https://…/auth/callback` lauten.
- **Fernseher-Anmeldung**: der OIDC-Client braucht den Gerätecode-Grant
  (`urn:ietf:params:oauth:grant-type:device_code`).
