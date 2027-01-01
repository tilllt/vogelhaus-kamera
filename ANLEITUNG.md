# Vogelhaus-Kamera – die Anleitung für junge Forscherinnen und Forscher

Diese Anleitung ist für dich, wenn du etwa 10 Jahre alt bist (oder einfach
Lust hast, etwas Neues zu lernen). Hier steht alles, was du brauchst, um dein
Vogelhaus mit einer kleinen Kamera auszustatten, die von allein Fotos macht,
wenn ein Vogel zu Besuch kommt.

Wenn du irgendwo ein Wort nicht verstehst, schau im **Wörterbuch** weiter unten
nach. Dort ist jedes schwierige Wort in einem Satz erklärt.

---

## 1. Die Idee in drei Sätzen

Du hast ein Vogelhaus. In das Vogelhaus baust du eine winzige Kamera ein.
Immer wenn ein Vogel ans Futter kommt, macht die Kamera ein Foto und schickt
es über dein WLAN an den Computer. Auf dem Computer kannst du die Fotos dann
in einer Bildergalerie anschauen.

Du musst also nie auf „Knips“ drücken. Die Kamera macht das ganz allein.

---

## 2. Wörterbuch – die schwierigen Wörter

| Wort | Was es bedeutet |
|------|-----------------|
| **ESP32-CAM** | Ein sehr kleiner Computer mit einer Kamera dran. Er ist so groß wie eine Streichholzschachtel und kann Fotos machen und per WLAN verschicken. |
| **Mikrocontroller** | So nennt man einen winzigen Computer, der nur eine bestimmte Aufgabe hat, zum Beispiel „Foto machen, wenn sich etwas bewegt“. |
| **Platine** | Eine dünne grüne Tafel, auf der die kleinen elektronischen Teile festgelötet sind. Der ESP32-CAM ist so eine Platine. |
| **Kameraauge (Objektiv)** | Die kleine runde Linse, durch die der ESP32-CAM schaut – so wie dein Auge. |
| **Bewegungsmelder (PIR)** | Ein kleines Bauteil, das spürt, wenn sich etwas Warmes bewegt. Das klappt, weil dein Körper und der eines Vogels Wärme ausstrahlen. |
| **Zeitauslöser** | Ein Wecker im Programm: Nach einer festen Zeit macht die Kamera ein Foto, ganz ohne Sensor. |
| **GPIO** | Ein „Anschlussbeinchen“ am ESP32-CAM. Über solche Beinchen kann er mit anderen Teilen reden, zum Beispiel mit dem Bewegungsmelder. |
| **Kabel / Draht** | Damit verbindest du die Teile. Strom fließt durch das Kabel wie Wasser durch einen Schlauch. |
| **Strom / 5 Volt** | Die Energie, die der ESP32-CAM braucht. 5 Volt ist die Spannung, die ein normales USB-Ladegerät liefert. |
| **WLAN** | Das Funknetz zu Hause, über das dein Handy und der Computer ins Internet kommen. Der ESP32-CAM benutzt dasselbe Netz. |
| **Server / Empfänger** | Ein Programm auf dem Computer, das auf Fotos wartet und sie speichert. Wir nennen es „Empfänger“. |
| **IP-Adresse** | Die „Hausnummer“ des Computers im WLAN, zum Beispiel `192.168.1.23`. Damit findet die Kamera den Empfänger. |
| **Port** | Eine bestimmte „Tür“ am Computer, durch die die Fotos ankommen. In unserem Fall ist das die Tür Nummer 8000. |
| **Programm / Sketch** | Eine Liste von Befehlen, die der ESP32-CAM ausführt. Bei Arduino heißt so ein Programm „Sketch“. |
| **Arduino IDE** | Ein kostenloses Programm auf dem Computer, mit dem du den Sketch schreiben und auf den ESP32-CAM hochladen kannst. |
| **Hochladen (Upload)** | Den fertigen Sketch vom Computer auf den ESP32-CAM übertragen. |
| **Bibliothek** | Eine Sammlung von fertigen Programmbefehlen, die man dazuladen kann. Für den ESP32-CAM ist die Kamera-Bibliothek schon beim ESP32-Paket dabei. |
| **Tiefschlaf (Deep Sleep)** | Ein Schlafzustand, in dem der ESP32-CAM fast keinen Strom braucht. Er wacht nur auf, wenn der Bewegungsmelder „Besuch!“ meldet. |
| **USB-TTL-Adapter** | Ein kleines Zwischenstück, mit dem du den ESP32-CAM an den Computer anschließen kannst. Der ESP32-CAM hat nämlich selbst keinen USB-Anschluss. |
| **JPEG** | Das Dateiformat, in dem die Fotos gespeichert werden. Daran erkennt man Fotos an der Endung `.jpg`. |

---

## 2b. Extra: Noch kein Bewegungsmelder? Trotzdem anfangen!

Der Bewegungsmelder ist nur einer von zwei Wegen, wie die Kamera merkt, wann sie ein Foto machen soll. Der zweite Weg ist ein **Zeitauslöser**: Die Kamera macht einfach nach der Uhr ein Foto, zum Beispiel jede Minute. Das nennt man auch Zeitraffer.

So geht es ohne Sensor:

1. In deiner `config.h` zwei Zeilen ändern:
   - `#define PIR_VORHANDEN 0` – wir haben noch keinen Bewegungsmelder
   - `#define KONTROLLFOTO_ALLE_MINUTEN 1` – jede Minute ein Foto (5 ist sparsamer)
2. Den Sketch hochladen, genau wie in Schritt 2 beschrieben. Beim Start macht die Kamera sofort ein Testfoto und danach immer im eingestellten Abstand.
3. Alles andere kannst du schon üben: Empfänger starten, Fotos in der Galerie ansehen, die Vogel-Erkennung ausprobieren, am Fernseher schauen.
4. Denk an den Strom: Ein Foto pro Minute braucht mehr Strom als eines pro Stunde. Für den Dauerbetrieb nimm lieber 5 oder 10 Minuten und ein USB-Netzteil.
5. Wenn der Bewegungsmelder da ist: Beinchen wie im Schaltplan anschließen (VCC an 5V, GND an GND, OUT an GPIO 13) und in der `config.h` `PIR_VORHANDEN 1` und `KONTROLLFOTO_ALLE_MINUTEN 0` eintragen. Der Sketch bleibt derselbe – du musst ihn nur neu hochladen.

## 2c. Extra: Die Kamera sucht selbst nach Bewegung (ganz ohne Sensor)

Es gibt noch einen dritten Weg: Die Kamera schaut selbst. Dafür bleibt sie die ganze Zeit wach (kein Schlafmodus) und nimmt fast jede Sekunde ein Bild auf. Sie teilt es in 32 × 24 Kästchen und merkt sich, wie hell jedes Kästchen ist. Wird ein Kästchen deutlich heller oder dunkler als im Bild davor, sagt sich die Kamera: „Da hat sich etwas bewegt!“ und schickt ein Foto.

Das ist praktisch, weil du keinen Bewegungsmelder brauchst. Aber du musst wissen:

- **Strom:** Weil die Kamera nie schläft, braucht sie dauerhaft Strom aus einem USB-Netzteil. Mit einem Akku ist sie schnell leer.
- **Wind und Schatten bewegen das Bild auch:** Blätter, Wolken und die Sonne können die Kamera ebenfalls „wecken“. Das ist nicht schlimm – schau dir die Fotos an. Kommen zu viele, mach die Empfindlichkeit kleiner (die Zahlen dafür stehen oben im Sketch bei `KB_…`).
- **Nachts ist es dunkel:** Ohne Blitz (der würde Vögel erschrecken) sieht die Kamera nachts fast nichts.

So schaltest du es ein: In der `config.h` `#define KAMERA_BEWEGUNG 1` setzen. In diesem Modus gibt es kein Testfoto beim Start; die Kamera schaut sofort los. `PIR_VORHANDEN` und `KONTROLLFOTO_ALLE_MINUTEN` werden dann nicht gebraucht.

## 2d. Extra: Aufspielen im Browser und Einrichten per Handy (Webflasher)

Du brauchst kein Arduino-Programm auf dem Computer. Die Aufspiel-Seite gibt es im Internet: unter der GitHub-Pages-Adresse eures Projekts (z. B. **https://<dein-github-name>.github.io/vogelhaus-kamera/** – frag einen Erwachsenen, welche Adresse euer Fork hat) und genauso auf deinem großen Server unter `https://<dein-server>/flasher`.

**Der ESP32-CAM hat keine USB-Buchse.** Zum Aufspielen brauchst du einen Adapter auf USB. Es gibt zwei Sorten:

- **ESP32-CAM-MB**: eine kleine Steck-Platine mit micro-USB-Buchse (oft „ESP32-CAM mit USB-Adapter“ gekauft). ESP32-CAM einfach hineindrücken. Manche haben einen kleinen IO0-Knopf: den beim Verbinden gedrückt halten, bis das Aufspielen beginnt.
- **USB-Seriell-Wandler** (FTDI, CH340 oder CP2102, 3,3 V) mit vier Drähten:

  | Adapter | ESP32-CAM |
  |---|---|
  | 5V | 5V |
  | GND | GND |
  | TXD | U0R (RX) |
  | RXD | U0T (TX) |

Dazu eine Brücke von **IO0** nach **GND** legen (IO0 ist einer der Anschlusspins am Board; GND steht meist direkt daneben). Hat dein Board einen **RST**-Knopf, kurz drücken – sonst einfach den Strom kurz abziehen und wieder anstecken.

1. Öffne die Seite auf einem Computer mit **Chrome** oder **Edge** (das klappt nur dort).
2. Verbinde den ESP32-CAM wie oben, lege die Brücke **IO0–GND** und starte ihn neu (RST drücken oder Strom kurz weg). Die Brücke bleibt dran, bis das Aufspielen fertig ist.
3. Auf der Seite **Verbinden** anklicken, im Fenster den USB-Anschluss auswählen (heißt oft „USB-Seriell“ oder „CH340“/„CP2102“) und warten, bis das Aufspielen fertig ist.
4. Brücke wegnehmen und den ESP32-CAM neu starten (Reset oder kurz vom Strom).
   **Kürzer (optional):** Auf der Webflasher-Seite ist das der Standard in **Schritt 2**: Schalter auf **Firmware neu aufspielen** lassen (Standard), Angaben für WLAN, Passwort, Server-Adresse, Geräteschlüssel und Betriebsmodus (Zeitauslöser, Bewegungsmelder-Sensor oder Bewegungserkennung per Kamera) eintragen und den Hauptknopf drücken. Nach dem Aufspielen das Fenster schließen, Brücke weg und die Kamera neu starten: Die Seite schickt die Angaben dann **automatisch** über das USB-Kabel an die Kamera und zeigt danach **Dieses Gerät besuchen**. Lässt man die Felder leer, wird nur die Firmware aufgespielt und man richtet wie beschrieben mit **Vogelhaus-Setup** ein. Für eine schon geflashte Kamera den Schalter auf **Nur Einstellungen senden** stellen: Dann prüft die Seite zuerst die Firmware-Version (mindestens `2026.12.31-12`) und sendet die Angaben; die Kamera muss dafür kurz neu gestartet werden. Die Kamera speichert alles, verbindet sich mit dem WLAN und ist 3 Minuten lang unter ihrer WLAN-Adresse erreichbar – der Knopf **Dieses Gerät besuchen** öffnet dort die Einrichtungsseite. Danach kannst du die Schritte 5 und 6 überspringen.
5. Mit dem Handy oder Computer das WLAN **Vogelhaus-Setup** suchen und verbinden (es ist offen). Dann im Browser `http://192.168.4.1` öffnen.
6. Auf der Einrichtungsseite ausfüllen: WLAN aus der Liste (2,4 GHz!), WLAN-Passwort, Server-Adresse, Name vom Vogelhaus und wie die Kamera auslösen soll (Zeitauslöser / Bewegungsmelder / Kamera-Bewegungssuche). Mit dem Knopf **Passwort anzeigen** siehst du, was du beim Passwort getippt hast. **Speichern** drücken. Klappt die Verbindung mit dem gespeicherten WLAN nicht, steht oben auf der Seite noch einmal drin, welches WLAN gespeichert ist – dann Passwort und 2,4 GHz prüfen und neu speichern.
7. Die Kamera startet neu, verbindet sich mit deinem WLAN und macht ein Testfoto.

**Praktisch:** Die Einstellungen bleiben in der Kamera gespeichert. Wenn du später ein anderes WLAN oder einen anderen Server willst, musst du nichts neu aufspielen – wie das geht, steht in Abschnitt 2f. Klappt das WLAN nicht mehr (neuer Router, neues Passwort), macht die Kamera beim Start von selbst wieder das WLAN **Vogelhaus-Setup** auf. Die Seite zeigt dein Passwort nicht an – leer lassen heißt „Passwort bleibt wie es war“.

## 2e. Extra: Neue Firmware ohne Kabel (OTA)

**OTA** heißt „over the air“, also „durch die Luft“. Gemeint ist: Die Kamera holt sich eine neue Firmware über das WLAN, ganz ohne USB-Kabel und ohne Computer-Programm.

**Einmal mit Kabel:** Damit das klappt, muss die Kamera einmal die neue Firmware mit OTA-Fähigkeit bekommen – per Webflasher (Abschnitt 2d) oder mit der Arduino IDE. Die ältere Firmware kann OTA noch nicht. Danach brauchst du das Kabel nicht mehr.

**Von allein:** Sobald die Kamera im WLAN ist, fragt sie nach der neuesten Version. Die Firmware liegt auf der GitHub-Seite eures Projekts (`https://<dein-github-name>.github.io/<repo>/firmware/latest.json`); klappt das nicht, fragt sie deinen Server (`https://<dein-server>/firmware/latest.json`). Ist dort eine andere Version als die eigene, lädt sie die neue Firmware (`vogelhaus.bin`), rechnet eine Prüfsumme nach (SHA-256 – das ist wie ein Fingerabdruck der Datei) und speichert sie in den zweiten Firmware-Platz. Erst wenn Größe und Prüfsumme genau passen, startet sie mit der neuen Firmware neu. Stimmt etwas nicht (WLAN weg, Datei kaputt), bleibt die alte Firmware einfach in Betrieb. Im Dauerbetrieb (Kamera-Bewegungssuche) schaut sie alle 6 Stunden nach.

**Von Hand:** Öffne die Einrichtungsseite (Abschnitt 2f: im WLAN **Vogelhaus-Setup** unter `http://192.168.4.1`, im 3-Minuten-Fenster unter der WLAN-Adresse der Kamera oder im Dauerbetrieb). Unten steht „Neue Firmware (OTA)“ mit der aktuellen Version. Dort eine Firmware-Datei (`.bin`) auswählen und **Firmware hochladen und neu starten** drücken.

**Wann sie nachsieht:** Im Zeitauslöser bei jedem Foto, im Modus Bewegungserkennung per Kamera alle 6 Stunden und im Bewegungsmelder-Modus bei jeder Bewegung – und einmal am Tag weckt sie sich zusätzlich selbst, damit sie auch ohne Bewegungen und ohne Kontrollfoto neue Firmware holt. Ein Neustart (Reset oder kurz vom Strom) prüft ebenfalls sofort. Die GitHub-Seite darf eine neue Version bis zu 10 Minuten lang noch nicht zeigen (Zwischenspeicher).

**Gut zu wissen:** Die Prüfsumme schützt vor halb geladenen oder vertauschten Dateien. Neue Firmware kommt aus dem Projekt (GitHub-Seite) oder von deinem eigenen Server. Auf der Einrichtungsseite steht die Versionsnummer, damit du siehst, was gerade läuft.

## 2f. Extra: Einstellungen später noch ändern

Du musst die Kamera nie neu aufspielen, um WLAN, Server-Adresse, Modus (Zeitauslöser, Bewegungsmelder, Bewegungserkennung per Kamera) oder Minuten zu ändern. Es gibt drei Wege:

1. **Gleich nach dem Einrichten:** Nach dem Senden im Webflasher (Schritt 2) ist die Kamera 3 Minuten lang unter ihrer WLAN-Adresse erreichbar – der grüne Knopf **Dieses Gerät besuchen** öffnet die Einrichtungsseite.
2. **Später mit USB in der Nähe:** Auf der Webflasher-Seite in **Schritt 3. Einstellungen später ändern** den Knopf **Einstellungen öffnen (Kamera neu starten)** drücken und die Kamera dann kurz neu starten (Reset oder kurz vom Strom). Die Kamera hört beim Start zwei Sekunden lang auf den Befehl, öffnet wieder ihre Seite für 3 Minuten und die Webflasher-Seite zeigt den Knopf **Dieses Gerät besuchen**.
3. **Im Modus Bewegungserkennung per Kamera:** Da die Kamera dort wach bleibt, ist die Einrichtungsseite (mit Live-Bild) dauerhaft unter ihrer WLAN-Adresse erreichbar (die Adresse steht im Log beim Start oder in deinem Router).

**Live-Bild beim Einrichten:** Auf der Einrichtungsseite steht oben der grüne Knopf **Live-Bild ansehen** (Adresse `/live`). Dort siehst du, was die Kamera gerade sieht – das Bild wird mehrmals pro Sekunde neu geladen. Das klappt auch schon im Einrichtungs-WLAN **Vogelhaus-Setup** unter `http://192.168.4.1/live`, ohne dass WLAN oder Server stimmen müssen. Beim ersten Aufruf braucht die Kamera ein paar Sekunden zum Starten.

**Achtung:** Im Modus Zeitauslöser und Bewegungsmelder schläft die Kamera zwischen den Fotos. Dann ist sie nur in den 3 Minuten nach dem Öffnen erreichbar – das ist Absicht, damit der Akku lange hält. Klappt das WLAN gar nicht mehr (neuer Router, neues Passwort), öffnet die Kamera von selbst wieder **Vogelhaus-Setup** unter `http://192.168.4.1`; dort stehen die bisherigen Werte schon drin.

## 3. Was du brauchst

Frag vorher einen Erwachsenen, ob du mitmachen darfst – besonders beim Strom
und beim Werkzeug.

- [ ] ein **ESP32-CAM** (die kleine Platine mit Kamera, meist „AI Thinker“ genannt)
- [ ] einen **Bewegungsmelder HC-SR501** (das ist der PIR-Sensor) – der kann auch später kommen, siehe den Extra-Kasten nach dem Wörterbuch
- [ ] **5 Kabel** zum Verbinden (am besten „Jumper-Kabel“ mit Steckern)
- [ ] ein **USB-TTL-Adapter** (3,3 V / 5 V) **oder** ein „ESP32-CAM-MB“-Adapterboard,
      an das du den ESP32-CAM direkt anstecken kannst
- [ ] ein **USB-Kabel**, das zum Adapter passt
- [ ] ein **USB-Netzteil** oder eine **Powerbank** für den Betrieb im Vogelhaus
- [ ] **Klebeband** oder Schrumpfschlauch, um die Kabel zu schützen
- [ ] ein **kleines wasserdichtes Gehäuse** oder eine Plastikdose für die Platine
- [ ] einen **Computer** (Windows, Mac oder Linux) mit WLAN
- [ ] einen **Erwachsenen** für: Kabel an der Stromversorgung, Bohren am
      Vogelhaus, Löten (falls nötig)

**Tipp:** Auf dem Foto von deiner Packung steht „ESP32-CAM NodeMCU 5V WiFi“.
Das ist genau die richtige Platine. Die Anleitung hier passt dazu.

---

## 4. Der Schaltplan – wie du alles verbindest

Der Bewegungsmelder hat drei Beinchen. Auf dem Sensor stehen kleine Namen
daneben: meist `VCC`, `GND` und `OUT` (manchmal heißen sie auch `+`, `-` und `OUT`).

Verbinde sie so:

| Bewegungsmelder | ESP32-CAM | Wofür? |
|-----------------|-----------|--------|
| VCC (oder +)    | 5V        | Strom hin zum Sensor |
| GND (oder −)    | GND       | Strom zurück |
| OUT             | GPIO 13   | „Bewegung!“-Signal |

So sieht es als Bild aus:

```
   Bewegungsmelder HC-SR501                ESP32-CAM
   ┌───────────────────────┐             ┌───────────────┐
   │  VCC  ───────────────────────────────┤ 5V            │
   │  GND  ───────────────────────────────┤ GND           │
   │  OUT  ───────────────────────────────┤ GPIO 13       │
   └───────────────────────┘             │               │
                                         │  (Kamera)     │
                                         │  (WLAN)       │
                                         └───────────────┘
```

Wichtig:

- **Niemals** VCC und GND vertauschen. Das kann die Platine kaputt machen.
- Der Bewegungsmelder braucht 5 Volt. Der ESP32-CAM auch.
- Achte darauf, dass kein Kabel locker ist. Wackelkontakte sind der häufigste
  Grund, warum etwas nicht funktioniert.
- Wenn du eine **Powerbank** benutzt: Manche Powerbanks schalten sich ab, wenn
  zu wenig Strom fließt. Der ESP32-CAM schläft die meiste Zeit und braucht dann
  fast nichts. Frag einen Erwachsenen, ob eure Powerbank das aushält, oder
  nimm ein USB-Netzteil mit Kabel.

---

## 5. Schritt 1: Den Empfänger auf dem Computer starten

Der Empfänger ist ein kleines Programm, das auf dem Computer läuft und auf
Fotos von der Kamera wartet.

1. Öffne den Ordner `software/empfaenger` aus diesem Projekt.
2. Installiere **Python 3** (falls noch nicht da): Frag einen Erwachsenen oder
   hole es von <https://www.python.org/downloads/>. Bei Windows setzt du beim
   Installieren das Häkchen bei „Add Python to PATH“.
3. Öffne ein Terminal (so heißt das schwarze Fenster, in dem man Befehle tippt):
   - Windows: Drücke die Windows-Taste, tippe `cmd` und drücke Enter.
   - Mac: Öffne „Terminal“.
   - Linux: Öffne „Terminal“.
4. Tippe in das Fenster:

   ```
   cd pfad/zum/ordner/software/empfaenger
   python3 empfaenger.py
   ```

   (Auf Windows heißt der Befehl oft einfach `python empfaenger.py`.)
5. Jetzt steht dort ungefähr:
   `Galerie im Browser: http://localhost:8000/`
6. Öffne diesen Link im Browser. Du siehst eine leere Galerie. Das ist richtig
   so! Sobald die Kamera ein Foto schickt, erscheint es hier.

**Woher weiß die Kamera, wie sie den Empfänger findet?**
Auf dem Computer musst du die **IP-Adresse** herausfinden. Öffne in einem
zweiten Terminalfenster:

- Windows: `ipconfig` und schau bei „IPv4-Adresse“ (z. B. `192.168.1.23`).
- Mac/Linux: `ifconfig` oder `ip addr` – such nach einer Zahl wie `192.168…`.

Diese Zahl schreibst du dir auf. Später brauchst du sie für die `config.h`.

---

## 6. Schritt 2: Den Sketch auf den ESP32-CAM bringen

Das ist der spannendste Teil: Du lädst das Programm auf den kleinen Computer.

### 6.1 Arduino IDE installieren

Lade die kostenlose **Arduino IDE** herunter und installiere sie:
<https://www.arduino.cc/en/software>

### 6.2 Das ESP32-Paket dazuholen

1. Öffne die Arduino IDE.
2. Gehe zu **Datei → Einstellungen**.
3. Trage bei „Zusätzliche Boardverwalter-URLs“ ein:
   `https://espressif.github.io/arduino-esp32/package_esp32_index.json`
4. Gehe zu **Werkzeuge → Board → Boardverwalter**.
5. Suche nach `esp32`, wähle das Paket **esp32 by Espressif Systems** und
   klicke auf **Installieren**. Das Dauert ein paar Minuten.

### 6.3 Datei vorbereiten

1. Öffne in der Arduino IDE die Datei `software/esp32cam-vogelhaus/esp32cam-vogelhaus.ino`.
   Merke dir den Ordner, in dem sie liegt.
2. Kopiere die Datei `config.h.example` im selben Ordner und nenne die Kopie
   **`config.h`** (nicht `.example` am Ende).
3. Öffne die `config.h` in der Arduino IDE und trage deine Werte ein:

```c
#define WLAN_NAME "DEIN_WLAN_NAME"
#define WLAN_PASSWORT "DEIN_WLAN_PASSWORT"
#define EMPFAENGER_Adresse "http://192.168.1.23:8000"
#define VOGELHAUS_NAME "gartenhaus"
```

   - `WLAN_NAME` = der Name deines WLANs, den du am Handy siehst.
   - `WLAN_PASSWORT` = das Passwort deines WLANs (frag einen Erwachsenen).
   - `EMPFAENGER_Adresse` = `http://` + die IP-Adresse deines Computers + `:8000`.
   - `VOGELHAUS_NAME` = ein Name für dein Vogelhaus.

   **Wichtig:** Dein WLAN muss **2,4 GHz** haben. Das ist die ältere Funkart –
   der ESP32-CAM kann kein 5-GHz-WLAN. Frag einen Erwachsenen, wenn du das
   nicht weißt.

### 6.4 Den ESP32-CAM an den Computer anschließen

Der ESP32-CAM hat keinen USB-Anschluss. Deshalb brauchst du einen Adapter
(USB-TTL-Adapter oder ESP32-CAM-MB). Verbinde so:

| ESP32-CAM | USB-TTL-Adapter | ESP32-CAM-MB |
|-----------|-----------------|--------------|
| 5V        | 5V              | einfach einstecken |
| GND       | GND             | |
| U0R (RX)  | TX              | |
| U0T (TX)  | RX              | |
| GPIO 0    | GND (zum Programmieren) | |

Die Kreuzung bei RX und TX ist kein Fehler: „Senden“ kommt auf „Empfangen“.

**So lädst du hoch:**

1. Verbinde **GPIO 0** mit **GND** (nur beim Hochladen). Beim ESP32-CAM-MB
   gibt es dafür einen kleinen Schalter.
2. Drücke einmal kurz den Reset-Knopf auf dem Board (oder steck den Strom ab
   und wieder an).
3. In der Arduino IDE: **Werkzeuge → Board → esp32 → AI Thinker ESP32-CAM**.
4. Wähle den richtigen **Anschluss (Port)**, unter dem dein Adapter erscheint
   (z. B. `/dev/ttyUSB0` oder `COM4`).
5. Klicke auf **Hochladen** (den Pfeil nach rechts oben).
6. Warte, bis „Hochladen abgeschlossen“ erscheint.
7. Trenne die GPIO-0-Verbindung zu GND wieder (beim ESP32-CAM-MB-Schalter
   umlegen) und drücke Reset.

Jetzt sollte der ESP32-CAM **sofort ein Testfoto** machen und an deinen
Empfänger schicken. Schau in die Galerie!

---

## 7. Schritt 3: Testen

1. Der Empfänger läuft noch.

2. Der ESP32-CAM blinkt/summt? Schau in der Arduino IDE unter
   **Werkzeuge → Serieller Monitor** (die Lupe oben rechts). Dort stehen
   Meldungen wie:

   ```
   WLAN ist da. Unsere Adresse: 192.168.1.45
   Foto ist 35420 Bytes gross. Schicke es an den Empfaenger ...
   Versuch 1: Antwort vom Empfaenger: 201
   Foto wurde geschickt!
   ```

3. Öffne die Galerie im Browser. Das Testfoto ist da? Super, es klappt!

4. Wackle mit der Hand vor dem Bewegungsmelder. Nach ein paar Sekunden
   sollte ein neues Foto in der Galerie auftauchen.

**Kein Foto?** Schau in Abschnitt 9 „Wenn etwas nicht klappt“.

---

## 8. Schritt 4: Einbau ins Vogelhaus

Jetzt wird es spannend: Die Kamera kommt ins Vogelhaus.

Bevor du anfängst:

> **Tierschutz-Regel:** Vögel sind stark geschützt. Störe sie nicht beim
> Brüten. Bau die Kamera nur ein, wenn gerade keine Vögel im Haus wohnen, und
> frag einen Erwachsenen. Öffne im Frühling und Sommer kein Nest, um zu
> gucken. Beleuchte das Haus nachts nicht mit der Blitzlampe. Halte Abstand
> und bleib ruhig. Das steht übrigens auch im Gesetz (Bundesnaturschutzgesetz)
> – Nester und Eier darf man nicht kaputt machen oder mitnehmen.

So baust du es ein:

1. **Loch für die Kamera:** Das Objektiv (die Linse) des ESP32-CAM soll durch
   eine kleine Öffnung in der Wand oder im Dach nach draußen schauen. Frag
   einen Erwachsenen beim Bohren/Schneiden.
2. **Bewegungsmelder nach außen:** Der PIR-Sensor muss die Eingangsöffnung
   sehen. Er kann mit einem Kabel durch eine kleine Öffnung mit dem ESP32-CAM
   verbunden werden.
3. **Wasserschutz:** Elektronik mag kein Wasser. Pack den ESP32-CAM in eine
   kleine Dose oder in eine Tüte mit einem Loch für das Objektiv. Kleb alles
   mit Klebeband ab.
4. **Die Kabel festkleben:** Am besten mit Klebeband oder Schrumpfschlauch,
   damit sie nicht wackeln.
5. **Strom:** USB-Netzteil (durch ein Fenster) oder Powerbank (in einer
   geschützten Dose). Kein offenes Kabel, das Regen oder Kinderhände
   erreichen können – Strom ist kein Spielzeug!
6. **Nicht in die Sonne schauen lassen:** Das Kameraauge mag es nicht, wenn
   es direkt in die Sonne schaut. Es kann dadurch kaputtgehen.
7. **Testfoto** machen, bevor du alles zumachst.

---

## 9. Wenn etwas nicht klappt

| Was du siehst | Was du tun kannst |
|---------------|-------------------|
| Arduino IDE sagt „Failed to connect“ oder „esptool“ | Drücktest du vor dem Hochladen den Reset-Knopf? Ist GPIO 0 mit GND verbunden? Ist der richtige Port gewählt? |
| Im seriellen Monitor steht „WLAN hat nicht geklappt“ | Prüfe WLAN-Name und Passwort in der `config.h` (Groß-/Kleinschreibung!). Geht dein WLAN wirklich auf 2,4 GHz? Steht der Router nicht zu weit weg? |
| „Foto konnte nicht geschickt werden“ | Läuft `empfaenger.py`? Stimmt die IP-Adresse im `EMPFAENGER_Adresse`? Sind Computer und ESP32-CAM im selben WLAN? |
| „Kamera startet nicht (Fehler …)“ | Ist das Flachbandkabel der Kamera richtig eingesteckt? Ist die Platine richtig versorgt (5 V)? |
| Kein Foto bei Bewegung | Zeigt der Bewegungsmelder in die richtige Richtung? Stell den Drehknopf für die Empfindlichkeit auf mittig. Manche Sensoren brauchen 30 Sekunden „Aufwärmzeit“ nach dem Einschalten. |
| Bilder sind zu dunkel oder zu hell | Das Bild ist ein Kamerabild – Licht braucht es. Bau die Kamera nicht in eine dunkle Ecke. Probier es mit mehr Tageslicht. |
| Alles klappt, aber es kommen keine E-Mails | Es gibt keine E-Mails. Die Fotos landen nur in der Galerie auf dem Computer. |

---

## 10. Wie das alles funktioniert (für Neugierige)

```
Bewegung ──▶ PIR-Sensor meldet „Besuch!“ (auf GPIO 13)
          ──▶ ESP32-CAM wacht aus dem Tiefschlaf auf
          ──▶ Kamera macht ein JPEG-Foto
          ──▶ WLAN: Foto per HTTP an den Empfänger schicken
          ──▶ Empfänger speichert es im Ordner „fotos“
          ──▶ Galerie zeigt es im Browser an
          ──▶ ESP32-CAM schläft wieder und spart Strom
```

- **HTTP** ist die Sprache, in der Computer im Internet reden. Der ESP32-CAM
  benutzt sie, um das Foto an den Empfänger zu schicken.
- Der Empfänger ist ein kleines Programm, das auf **Port 8000** lauscht.
- Jedes Foto bekommt einen Dateinamen mit Datum und Uhrzeit, damit du später
  siehst, wann welcher Vogel da war.

---

## 11. Ideen zum Weiterforschen

- **Vogelarten bestimmen:** Vergleiche die Fotos mit einem Vogelbestimmungsbuch
  oder frag eine Erwachsene, die sich auskennt. Schreib eine Liste: Welcher
  Vogel wann?
- **Zählung:** Wie viele Fotos kommen an einem Tag? Mach eine Tabelle für eine
  Woche. (Das nennt man „Statistik“.)
- **Uhrzeiten:** Wann kommen die Vögel am liebsten? Morgens? Mittags?
- **Wetter:** Kommen bei Regen weniger Vögel?
- **Bessere Fotos:** Probier andere Werte in der `config.h` aus, zum Beispiel
  `FOTO_QUALITAET` von 12 auf 20.
- **Eigene Ideen:** Was würdest du an der Kamera noch ändern?

---

## 12. Am Fernseher anschauen

Du kannst die Fotos auch auf dem Fernseher sehen!

- **So geht es am einfachsten:** Öffne auf dem Fernseher den Browser (die App
  heißt oft „Internet“) und tippe die Adresse von eurem Vogelhaus-Server ein,
  dann ein Schrägstrich und `tv` – zum Beispiel `https://vogelhaus.example.com/tv`.
- Auf dem Fernseher brauchst du keine Tastatur: Mit den Pfeiltasten auf der
  Fernbedienung fährst du durch die Bilder. **OK** macht ein Bild groß.
  **Zurück** bringt dich wieder raus.
- Damit der Fernseher hinein darf, zeigt er dir einen **Code**. Den Code
  tippst du auf dem Handy oder Computer auf der Seite vom Anmeldedienst ein
  und bestätigst ihn. Danach ist der Fernseher angemeldet.
- Wer möchte, kann auch eine eigene Fernseher-App installieren. Wie das geht,
  steht in `tv-app/README.md` – das ist eher etwas für Erwachsene.

**Wichtig:** Die Fernseher-Seite funktioniert nur, wenn der große Server
läuft (`server/` und `deploy/`). Der kleine Python-Empfänger kann das nicht.

## 13. Wo ist was im Projekt?

```
README.md                      Startseite mit Überblick
ANLEITUNG.md                   Diese Anleitung
software/
  esp32cam-vogelhaus/          Der Sketch für den ESP32-CAM
    esp32cam-vogelhaus.ino     Das Programm
    config.h.example           Vorlage für deine Einstellungen
  empfaenger/
    empfaenger.py              Das Empfänger-Programm für den Computer
server/                        Großer Server in Go (Galerie durchsuchen,
                               Vogel-Erkennung, Anmeldung) – für Erwachsene
tv-app/                        App für Samsung-Fernseher – für Erwachsene
deploy/                        Wie man den großen Server mit PicoIDP
                               (Anmeldung) startet – für Erwachsene
docs/VOGELERKENNUNG.md         Welche Dienste Vögel erkennen können
```

Fertig? Dann viel Spaß beim Vogelbeobachten! 🐦
