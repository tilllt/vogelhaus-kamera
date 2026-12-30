# Vogelhaus-App für den Samsung Smart TV

Die Galerie auf dem Fernseher – mit der Fernbedienung bedienbar.

Es gibt zwei Wege, und beide nutzen dieselbe Seite auf dem Server:

1. **Ohne Einrichtung (empfohlen für den Anfang):** Auf dem Fernseher den
   Browser öffnen und `https://<dein-vogelhaus-server>/tv` aufrufen. Die Seite
   ist genau für den Fernseher gebaut (große Kacheln, Steuerkreuz-Navigation).
2. **Als eigene App (Tizen-Web-App):** `tv-app/` enthält eine kleine
   Samsung-TV-App, die nur die Server-Adresse abfragt und dann dieselbe
   `/tv`-Seite lädt. Sie erscheint im Startmenü des Fernsehers.

## Bedienung mit der Fernbedienung

| Taste | Wirkung |
|-------|---------|
| ◀ ▶ ▲ ▼ | Kacheln auswählen |
| OK | Foto groß anzeigen |
| ◀ ▶ (groß) | vorheriges / nächstes Foto |
| Zurück | Großansicht schließen (sonst nach oben scrollen) |
| Filter oben („Alle“, Hausname, „Vorschläge“, „Bestätigt“) | Auswahl mit OK |

Neue Fotos erscheinen alle 60 Sekunden von selbst, ohne dass der Fokus
verloren geht; neue Bilder tragen kurz ein rotes **NEU**.

## Anmelden am Fernseher

Auf dem Fernseher tippt man ungern Passwörter. Deshalb zeigt `/tv/anmelden`
einen **Code**:

1. Der Fernseher holt sich einen Code (z. B. `ABCD-EFGH`) und zeigt die
   Adresse des Anmeldedienstes an.
2. Diese Adresse auf Handy oder Computer öffnen, den Code eingeben und mit dem
   eigenen Konto bestätigen (PicoIDP, Seite `/device`).
3. Der Fernseher merkt es nach wenigen Sekunden und zeigt die Galerie.

Technisch ist das der OAuth-2.0-Gerätecode-Ablauf (RFC 8628). Dafür muss beim
Client in PicoIDP die Grant-Art `urn:ietf:params:oauth:grant-type:device_code`
erlaubt sein (neben `authorization_code`).

## App bauen

Voraussetzungen: Zip-Werkzeug zum Bauen des Pakets; zum Signieren und
Installieren die **Tizen Studio** (mit TV-Erweiterung) oder die Tizen CLI.

```bash
cd tv-app
./package.sh          # erzeugt vogelhaus-tv.wgt (unsigniert)
```

Ein unsigniertes `.wgt` nimmt ein Samsung-Fernseher nicht an. Dazu in der
Tizen Studio:

1. **Certificate Manager** öffnen: Samsung-Konto anmelden, ein Zertifikat für
   **Samsung TV** anlegen (Author + Distributor; der Distributor braucht die
   DUID des Fernsehers – die zeigt Tizen Studio beim Anschließen an).
2. Das Projekt `tv-app/` als *Tizen Web Project* öffnen (oder das bestehende
   Projekt nutzen) und **Package → Tizen Package** mit dem TV-Zertifikat
   ausführen. Dabei entsteht das signierte `vogelhaus-tv.wgt`.
3. Am Fernseher **Developer Mode** einschalten: Apps → Ziffern `1 2 3 4 5` →
   Developer mode **On** → IP-Adresse des Rechners eintragen → neu starten.
4. Auf dem Rechner:
   ```bash
   sdb connect <IP-des-Fernsehers>:26101
   tizen install -n vogelhaus-tv.wgt -t <Name-des-Fernsehers>
   ```
5. Am Fernseher die App **Vogelhaus** starten und die Server-Adresse eingeben
   (z. B. `https://vogelhaus.example.com`); sie wird gespeichert.

Beim Start der App wird die Adresse abgefragt. Ein Direktaufruf mit
`?server=https://…` ist nur für die Entwicklung gedacht.

## Aufbau

| Datei | Zweck |
|-------|-------|
| `config.xml` | Tizen-Manifest (App-Kennung, Rechte `internet`, Profil `tv-samsung`) |
| `index.html`, `js/app.js`, `css/app.css` | Startseite: Server-Adresse merken und `/tv` öffnen |
| `icon.png` | App-Symbol (117 × 117) |
| `package.sh` | baut das `.wgt`-Archiv (ohne Signatur) |

Die eigentliche Galerie-Oberfläche (`/tv`, `/static/tv.js`, `/static/tv.css`)
liefert der Go-Server aus `../server`. So gibt es nur eine Oberfläche für
Browser und App, und Änderungen daran sind sofort auf dem Fernseher, ohne die
App neu zu installieren.

## Ohne App: nur der Fernseher-Browser

Samsung-Fernseher ab etwa 2015 haben einen Browser. Dort
`https://<server>/tv` aufrufen und als Favorit speichern. Die Anmeldung
funktioniert genauso über den Code. Das ist der schnellste Weg, wenn keine
Tizen Studio zur Hand ist.
