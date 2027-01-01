/*
 * Vogelhaus-Kamera fuer ESP32-CAM (AI Thinker)
 * --------------------------------------------
 * Was macht dieses Programm?
 *   1. Der ESP32-CAM wartet auf ein Ereignis: Bewegungsmelder, Uhr oder
 *      eigene Bild-Bewegungssuche.
 *   2. Dann macht er ein Foto und schickt es per WLAN an den Empfaenger
 *      (empfaenger.py oder der grosse Server im selben WLAN).
 *   3. Danach schlaeft er wieder und spart Strom (ausser im Modus
 *      Kamera-Bewegungssuche, da bleibt er wach).
 *
 * Einrichten ohne neues Hochladen:
 *   Beim ersten Start (oder wenn das WLAN nicht klappt) macht die Kamera ein
 *   eigenes WLAN "Vogelhaus-Setup" auf. Darin oeffnet man http://192.168.4.1
 *   und traegt WLAN, Server-Adresse, Name und Modus ein. Die Seite ist auch
 *   der WLAN-Konfigurator. Alles wird im Speicher der Kamera gemerkt.
 *
 * Hardware:
 *   - ESP32-CAM "AI Thinker" (mit Kamera, 5 V Versorgung)
 *   - Bewegungsmelder HC-SR501 (optional): VCC an 5V, GND an GND, OUT an GPIO 13
 *
 * Diese Datei gehoert in einen Ordner namens "esp32cam-vogelhaus",
 * zusammen mit deiner config.h.
 */

#include <WiFi.h>
#include <WiFiClientSecure.h>
#include <HTTPClient.h>
#include <esp_camera.h>
#include <Preferences.h>
#include <WebServer.h>
#include <DNSServer.h>
#include <img_converters.h>
#include <Update.h>
#include <psa/crypto.h>
#include "config.h"

// Fehlt eine Angabe in config.h, gelten diese Startwerte.
#ifndef PIR_VORHANDEN
#define PIR_VORHANDEN 1
#endif
#ifndef KAMERA_BEWEGUNG
#define KAMERA_BEWEGUNG 0
#endif

// Firmware-Version fuer OTA. Bei jeder neuen Firmware hier hochzaehlen
// (z. B. ...-4); webflasher-bauen.sh schreibt sie mit in latest.json.
#define FIRMWARE_VERSION "2026.12.31-19"
// Version der seriellen Einstellungs-Schnittstelle; der Webflasher fragt sie
// vor dem Senden mit "VH-INFO" ab und verweigert das Senden bei zu alter Firmware.
#define VH_PROTOKOLL 2

// Wo die Kamera neue Firmware sucht. Beim Bauen ueber webflasher-bauen.sh
// wird das automatisch auf die GitHub-Pages-Seite deines Repos gesetzt (oder
// auf den Wert von OTA_ADRESSE). Ohne Angabe wird nur der eigene Server gefragt.
#ifndef OTA_ADRESSE
#define OTA_ADRESSE ""
#endif

// --- Anschluss-Pins der Kamera auf dem AI-Thinker-Board (nicht aendern) ---
#define CAM_PIN_PWDN   32
#define CAM_PIN_RESET  -1
#define CAM_PIN_XCLK    0
#define CAM_PIN_SIOD   26
#define CAM_PIN_SIOC   27
#define CAM_PIN_D7     35
#define CAM_PIN_D6     34
#define CAM_PIN_D5     39
#define CAM_PIN_D4     36
#define CAM_PIN_D3     21
#define CAM_PIN_D2     19
#define CAM_PIN_D1     18
#define CAM_PIN_D0      5
#define CAM_PIN_VSYNC  25
#define CAM_PIN_HREF   23
#define CAM_PIN_PCLK   22

// --- Pins fuer Bewegungsmelder und Blitz-Lampe ---
#define PIR_PIN      GPIO_NUM_13
#define BLITZ_LED_PIN 4

// --- Merker, der auch im Schlaf erhalten bleibt ---
RTC_DATA_ATTR uint32_t bootNummer = 0;
// Nach dem Einrichten per USB-Kabel einmal kurz im WLAN erreichbar bleiben.
RTC_DATA_ATTR bool konfigFenster = false;

// --- Einstellungen (Startwerte aus config.h, aenderbar per Einrichtungsseite) ---
struct Einstellungen {
  String wlanName;
  String wlanPasswort;
  String empfaenger;
  String haus;
  String schluessel;
  uint8_t modus;       // 0 = Zeitausloeser, 1 = Bewegungsmelder, 2 = Kamera-Bewegung
  uint16_t intervall;  // Minuten (Zeitausloeser bzw. Kontrollfoto; 0 = aus)
};
static Einstellungen einst;
static void konfigurationsPortal();  // unten ausgefuehrt
static void konfigServerDauerbetriebVorbereiten();
static void konfigServerDauerbetriebBedienen();

static uint8_t standardModus() {
#if KAMERA_BEWEGUNG
  return 2;
#elif PIR_VORHANDEN
  return 1;
#else
  return 0;
#endif
}

static uint16_t standardIntervall() {
#if KAMERA_BEWEGUNG
  return 0;
#elif PIR_VORHANDEN
  return KONTROLLFOTO_ALLE_MINUTEN;
#else
#if (KONTROLLFOTO_ALLE_MINUTEN > 0)
  return KONTROLLFOTO_ALLE_MINUTEN;
#else
  return 5;
#endif
#endif
}

static void einstellungenLaden() {
  einst.wlanName = WLAN_NAME;
  einst.wlanPasswort = WLAN_PASSWORT;
  einst.empfaenger = EMPFAENGER_Adresse;
  einst.haus = VOGELHAUS_NAME;
  einst.schluessel = GERAET_SCHLUESSEL;
  einst.modus = standardModus();
  einst.intervall = standardIntervall();

  // Die Beispielwerte aus config.h.example sind Platzhalter, keine echte
  // Einrichtung. Das muss VOR dem NVS-Lesen passieren und darf nicht durch
  // ein fruehes return uebersprungen werden: nach einem frischen Flash gibt
  // es den NVS-Bereich "vogelhaus" noch nicht, p.begin(..., true) liefert
  // dann false. Frueher blieb dadurch "DEIN_WLAN_NAME" stehen und die Kamera
  // versuchte vergeblich, sich mit diesem Platzhalter zu verbinden.
  if (einst.wlanName == F("DEIN_WLAN_NAME")) einst.wlanName = "";
  if (einst.wlanPasswort == F("DEIN_WLAN_PASSWORT")) einst.wlanPasswort = "";
  if (einst.empfaenger == F("http://192.168.1.23:8000")) einst.empfaenger = "";

  Preferences p;
  if (p.begin("vogelhaus", true)) {
    if (p.isKey("ssid")) einst.wlanName = p.getString("ssid", einst.wlanName);
    if (p.isKey("pass")) einst.wlanPasswort = p.getString("pass", einst.wlanPasswort);
    if (p.isKey("url")) einst.empfaenger = p.getString("url", einst.empfaenger);
    if (p.isKey("haus")) einst.haus = p.getString("haus", einst.haus);
    if (p.isKey("key")) einst.schluessel = p.getString("key", einst.schluessel);
    if (p.isKey("modus")) einst.modus = p.getUChar("modus", einst.modus);
    if (p.isKey("min")) einst.intervall = p.getUShort("min", einst.intervall);
    p.end();
  }

  if (einst.modus > 2) einst.modus = 0;
  if (einst.intervall > 1440) einst.intervall = 1440;
  while (einst.empfaenger.endsWith("/")) einst.empfaenger.remove(einst.empfaenger.length() - 1);
}

static bool einstellungenSpeichern() {
  Preferences p;
  if (!p.begin("vogelhaus", false)) {
    Serial.println("Speicher nicht erreichbar.");
    return false;
  }
  // putString() meldet 0 Bytes bei leeren Werten. Leere Angaben sind aber
  // vollkommen okay (z. B. kein Geraeteschluessel), deshalb nur dann
  // als Fehler werten, wenn ein nicht-leerer Wert nicht geschrieben wurde.
  bool ok = true;
  ok = ok && (einst.wlanName.length() == 0 || p.putString("ssid", einst.wlanName) > 0);
  ok = ok && (einst.wlanPasswort.length() == 0 || p.putString("pass", einst.wlanPasswort) > 0);
  ok = ok && (einst.empfaenger.length() == 0 || p.putString("url", einst.empfaenger) > 0);
  ok = ok && (einst.haus.length() == 0 || p.putString("haus", einst.haus) > 0);
  ok = ok && (einst.schluessel.length() == 0 || p.putString("key", einst.schluessel) > 0);
  ok = ok && p.putUChar("modus", einst.modus) > 0;
  ok = ok && p.putUShort("min", einst.intervall) > 0;
  p.end();
  return ok;
}

// --- Erstes WLAN direkt beim Aufspielen mitgeben (ueber die serielle Leitung) ---
// Die Webflasher-Seite schickt nach dem Aufspielen einfache Textzeilen:
//   VH-SSID <name>
//   VH-PASS <passwort>
//   VH-URL  <server-adresse>
//   VH-SET
// Daraufhin speichert die Kamera die Einstellungen und antwortet "VH-OK",
// bevor sie neu startet. Das funktioniert nur ueber das USB-Kabel.
static String serPuffer;
static String serSsid, serPass, serUrl, serKey;
static bool serPassGesetzt = false;
static bool serKeyGesetzt = false;
static int serModus = -1;
static int serMin = -1;

// Liste der WLANs in der Umgebung ueber die serielle Leitung schicken
// (fuer die Auswahl im Webflasher): Zeilen "VH-AP<TAB>name<TAB>dBm",
// am Ende "VH-APENDE".
static void serielleWlanListeSenden() {
  WiFi.scanDelete();
  int n = WiFi.scanNetworks();
  for (int i = 0; i < n && i < 20; i++) {
    String name = WiFi.SSID(i);
    if (name.length() == 0) continue;
    Serial.print("VH-AP\t");
    Serial.print(name);
    Serial.print("\t");
    Serial.println(WiFi.RSSI(i));
  }
  Serial.println("VH-APENDE");
  WiFi.scanDelete();
}

static void serielleEinstellungenLesen() {
  while (Serial.available() > 0) {
    char c = (char)Serial.read();
    if (c == '\r') continue;
    if (c != '\n') {
      if (serPuffer.length() < 200) serPuffer += c;
      continue;
    }
    String zeile = serPuffer;
    serPuffer = "";
    if (zeile.startsWith("VH-SSID ")) {
      serSsid = zeile.substring(8);
    } else if (zeile.startsWith("VH-PASS ")) {
      serPass = zeile.substring(8);
      serPassGesetzt = true;
    } else if (zeile.startsWith("VH-URL ")) {
      serUrl = zeile.substring(7);
      serUrl.trim();
      while (serUrl.endsWith("/")) serUrl.remove(serUrl.length() - 1);
    } else if (zeile.startsWith("VH-KEY ")) {
      serKey = zeile.substring(7);
      serKeyGesetzt = true;
    } else if (zeile.startsWith("VH-MODUS ")) {
      serModus = zeile.substring(9).toInt();
    } else if (zeile.startsWith("VH-MIN ")) {
      serMin = zeile.substring(7).toInt();
    } else if (zeile == "VH-INFO") {
      Serial.printf("VH-INFO %s %d\n", FIRMWARE_VERSION, VH_PROTOKOLL);
      Serial.flush();
    } else if (zeile == "VH-SCAN") {
      serielleWlanListeSenden();
    } else if (zeile == "VH-KONFIG") {
      // Einrichtungsseite spaeter noch einmal oeffnen (3 Minuten im WLAN).
      Serial.println("VH-KONFIG-OK");
      Serial.flush();
      konfigFenster = true;
      delay(200);
      ESP.restart();
    } else if (zeile == "VH-SET") {
      if (serSsid.length() == 0 || serUrl.length() == 0 ||
          (!serUrl.startsWith("http://") && !serUrl.startsWith("https://"))) {
        Serial.println("VH-ERR");
        continue;
      }
      einst.wlanName = serSsid;
      if (serPassGesetzt) einst.wlanPasswort = serPass;
      einst.empfaenger = serUrl;
      if (serKeyGesetzt) einst.schluessel = serKey;
      if (serModus >= 0 && serModus <= 2) einst.modus = (uint8_t)serModus;
      if (serMin >= 0) einst.intervall = (uint16_t)(serMin > 1440 ? 1440 : serMin);
      if (einst.haus.length() == 0) einst.haus = String(VOGELHAUS_NAME);
      if (!einstellungenSpeichern()) {
        Serial.println("VH-ERR");
        continue;
      }
      Serial.println("VH-OK");
      Serial.flush();
      konfigFenster = true;  // nach dem Neustart 3 Minuten im WLAN erreichbar
      delay(500);
      ESP.restart();
    }
  }
}

// --- Bewegungssuche mit der Kamera (Modus 2) ---
// Das Bild wird in kleine Kaestchen geteilt (32 x 24). Pro Kaestchen wird
// die Helligkeit gemerkt. Ist ein Kaestchen deutlich heller oder dunkler als
// im Bild davor, hat sich dort etwas veraendert.
#define KB_SPALTEN       32
#define KB_ZEILEN        24
#define KB_ABSTAND_MS    700    // so oft wird ein Bild verglichen
#define KB_MINDESTZELLEN 10     // so viele Kaestchen muessen sich aendern
#define KB_EMPFINDLICHKEIT 20   // Unterschied der Helligkeit (0-255)
#define KB_PAUSE_SEKUNDEN 15    // nach einem Foto so lange Pause

static uint8_t kbAlt[KB_SPALTEN * KB_ZEILEN];
static uint8_t kbNeu[KB_SPALTEN * KB_ZEILEN];
static bool kbAltGueltig = false;
static uint8_t *kbRgb = NULL;

// Helligkeit (Graustufe) je Kaestchen ausrechnen.
static void kbRaster(const uint8_t *rgb, int w, int h, uint8_t *ziel) {
  for (int zy = 0; zy < KB_ZEILEN; zy++) {
    int y0 = zy * h / KB_ZEILEN;
    int y1 = (zy + 1) * h / KB_ZEILEN;
    for (int zx = 0; zx < KB_SPALTEN; zx++) {
      int x0 = zx * w / KB_SPALTEN;
      int x1 = (zx + 1) * w / KB_SPALTEN;
      int schrittX = (x1 - x0) > 8 ? (x1 - x0) / 8 : 1;
      int schrittY = (y1 - y0) > 8 ? (y1 - y0) / 8 : 1;
      uint32_t summe = 0, anzahl = 0;
      for (int y = y0; y < y1; y += schrittY) {
        for (int x = x0; x < x1; x += schrittX) {
          const uint8_t *p = rgb + ((size_t)y * w + x) * 3;
          summe += (uint32_t)p[0] * 299 + p[1] * 587 + p[2] * 114;
          anzahl += 1000;
        }
      }
      ziel[zy * KB_SPALTEN + zx] = anzahl ? (uint8_t)(summe / anzahl) : 0;
    }
  }
}

// Wie viele Kaestchen haben sich gegenueber dem letzten Bild geaendert?
static int kbGeaenderteZellen(const uint8_t *neu) {
  int zellen = 0;
  for (int i = 0; i < KB_SPALTEN * KB_ZEILEN; i++) {
    int d = (int)neu[i] - (int)kbAlt[i];
    if (d < 0) d = -d;
    if (d >= KB_EMPFINDLICHKEIT) zellen++;
  }
  return zellen;
}

// Optional: Flash-Lampe aus lassen, damit Voegel nicht erschrecken.
static void blitzVorbereiten() {
#if BLITZ_ERLAUBT
  pinMode(BLITZ_LED_PIN, OUTPUT);
  digitalWrite(BLITZ_LED_PIN, HIGH);
#else
  pinMode(BLITZ_LED_PIN, OUTPUT);
  digitalWrite(BLITZ_LED_PIN, LOW);
#endif
}

static bool kameraBereit = false;

// Kamera-Sensor ueber seinen PWDN-Pin stromlos setzen. Der ESP32-CAM schaltet
// die Kamera im Tiefschlaf sonst nicht ab; nach vielen Schlafrunden bleibt der
// Sensor manchmal haengen und meldet sich beim naechsten Start nicht mehr am
// I2C-Bus (Fehler 0x106). Deshalb vor jedem Start einen kurzen Reset-Puls
// geben und vor dem Schlafen den Sensor abschalten.
static void kameraStromAus() {
#if CAM_PIN_PWDN >= 0
  pinMode(CAM_PIN_PWDN, OUTPUT);
  digitalWrite(CAM_PIN_PWDN, HIGH);
#endif
}

static void kameraStromPuls() {
#if CAM_PIN_PWDN >= 0
  pinMode(CAM_PIN_PWDN, OUTPUT);
  digitalWrite(CAM_PIN_PWDN, HIGH);
  delay(120);
  digitalWrite(CAM_PIN_PWDN, LOW);
  delay(120);
#endif
}

bool kameraStarten() {
  if (kameraBereit) return true;
  camera_config_t config = {};
  config.ledc_channel = LEDC_CHANNEL_0;
  config.ledc_timer   = LEDC_TIMER_0;
  config.pin_d0       = CAM_PIN_D0;
  config.pin_d1       = CAM_PIN_D1;
  config.pin_d2       = CAM_PIN_D2;
  config.pin_d3       = CAM_PIN_D3;
  config.pin_d4       = CAM_PIN_D4;
  config.pin_d5       = CAM_PIN_D5;
  config.pin_d6       = CAM_PIN_D6;
  config.pin_d7       = CAM_PIN_D7;
  config.pin_xclk     = CAM_PIN_XCLK;
  config.pin_pclk     = CAM_PIN_PCLK;
  config.pin_vsync    = CAM_PIN_VSYNC;
  config.pin_href     = CAM_PIN_HREF;
  config.pin_sccb_sda = CAM_PIN_SIOD;
  config.pin_sccb_scl = CAM_PIN_SIOC;
  config.pin_pwdn     = CAM_PIN_PWDN;
  config.pin_reset    = CAM_PIN_RESET;
  config.xclk_freq_hz = 20000000;
  config.pixel_format = PIXFORMAT_JPEG;
  config.jpeg_quality = FOTO_QUALITAET;
  config.jpeg_buffer_size = 0;

  // Genau wie in der offiziellen ESP32-CAM-Referenz (CameraWebServer):
  // mit PSRAM zwei Frame-Buffer und das neueste Bild nehmen, ohne PSRAM
  // nur einen Buffer und auf ein neues Bild warten.
  if (psramFound()) {
    config.frame_size   = FRAMESIZE_SVGA;   // 800 x 600 Pixel
    config.fb_location  = CAMERA_FB_IN_PSRAM;
    config.fb_count     = 2;
    config.grab_mode    = CAMERA_GRAB_LATEST;
  } else {
    config.frame_size   = FRAMESIZE_VGA;    // 640 x 480 Pixel
    config.fb_location  = CAMERA_FB_IN_DRAM;
    config.fb_count     = 1;
    config.grab_mode    = CAMERA_GRAB_WHEN_EMPTY;
  }

  for (int versuch = 1; versuch <= 3; versuch++) {
    kameraStromPuls();
    esp_err_t err = esp_camera_init(&config);
    if (err == ESP_OK) {
      kameraBereit = true;
      if (versuch > 1) Serial.printf("Kamera laeuft (Versuch %d).\n", versuch);
      return true;
    }
    Serial.printf("Kamera-Start fehlgeschlagen (Versuch %d/3, Fehler 0x%x)\n", versuch, err);
    esp_camera_deinit();
    delay(300);
  }
  return false;
}

bool wlanVerbinden() {
  Serial.printf("Verbinde mit WLAN \"%s\" ...\n", einst.wlanName.c_str());
  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);
  WiFi.begin(einst.wlanName.c_str(), einst.wlanPasswort.c_str());

  unsigned long start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 20000) {
    serielleEinstellungenLesen();
    delay(250);
    Serial.print(".");
  }
  Serial.println();

  if (WiFi.status() != WL_CONNECTED) {
    Serial.println("WLAN hat nicht geklappt. Pruefe Name, Passwort und 2,4 GHz.");
    return false;
  }
  Serial.print("WLAN ist da. Unsere Adresse: ");
  Serial.println(WiFi.localIP());
  return true;
}

// Bild vom Sensor holen. Der Sensor liefert manchmal beim allerersten Abruf
// kein Bild, obwohl die Initialisierung geklappt hat. Deshalb kurz warten,
// nochmal fragen und notfalls die Kamera einmal neu initialisieren.
static camera_fb_t *fotoNehmen() {
  camera_fb_t *fb = esp_camera_fb_get();
  if (!fb) {
    Serial.println("Foto-Abruf fehlgeschlagen. Ich versuche es gleich nochmal ...");
    delay(400);
    fb = esp_camera_fb_get();
  }
  if (!fb) {
    Serial.println("Foto-Abruf fehlgeschlagen. Ich starte die Kamera neu ...");
    esp_camera_deinit();
    kameraBereit = false;
    if (!kameraStarten()) return NULL;
    fb = esp_camera_fb_get();
  }
  return fb;
}

bool fotoSenden() {
  camera_fb_t *fb = fotoNehmen();
  if (!fb) {
    Serial.println("Foto hat nicht geklappt.");
    return false;
  }

  Serial.printf("Foto ist %u Bytes gross. Schicke es an den Empfaenger ...\n", fb->len);

  bool erfolg = false;
  for (int versuch = 1; versuch <= 2 && !erfolg; versuch++) {
    HTTPClient http;
    WiFiClientSecure secure;
    WiFiClient plain;
    String url = einst.empfaenger + "/foto?haus=" + einst.haus;
    if (url.startsWith("https://")) {
      secure.setInsecure();  // verschluesselt, ohne Zertifikatspruefung (fuer den Einstieg)
      http.begin(secure, url);
    } else {
      http.begin(plain, url);
    }
    http.setTimeout(20000);
    http.addHeader("Content-Type", "image/jpeg");
    http.addHeader("X-Vogelhaus", einst.haus);
    if (einst.schluessel.length() > 0) {
      http.addHeader("X-Geraet-Schluessel", einst.schluessel);
    }

    int code = http.POST(fb->buf, fb->len);
    Serial.printf("Versuch %d: Antwort vom Empfaenger: %d\n", versuch, code);
    erfolg = (code == 200 || code == 201);
    http.end();
    if (!erfolg) delay(2000);
  }

  esp_camera_fb_return(fb);
  return erfolg;
}

// --- OTA: neue Firmware vom Server holen ----------------------------------
// Der Server legt unter <Server>/firmware/latest eine kleine Auskunft ab:
//   {"version":"...","file":"vogelhaus.bin","sha256":"...","size":123}
// Die Kamera vergleicht die Version mit ihrer eigenen. Ist sie anders, laedt
// sie <Server>/firmware/vogelhaus.bin, prueft die SHA-256-Pruefsumme und
// schreibt das Abbild in den zweiten App-Speicherplatz (Partition ota_1).
// Erst wenn alles passt, wird umgeschaltet und neu gestartet.

static String jsonWert(const String &json, const char *schluessel) {
  String muster = String("\"") + schluessel + "\"";
  int p = json.indexOf(muster);
  if (p < 0) return "";
  p = json.indexOf(':', p + muster.length());
  if (p < 0) return "";
  p = json.indexOf('"', p + 1);
  if (p < 0) return "";
  int e = json.indexOf('"', p + 1);
  if (e < 0) return "";
  return json.substring(p + 1, e);
}

static long jsonZahl(const String &json, const char *schluessel) {
  String muster = String("\"") + schluessel + "\"";
  int p = json.indexOf(muster);
  if (p < 0) return -1;
  p = json.indexOf(':', p + muster.length());
  if (p < 0) return -1;
  String rest = json.substring(p + 1);
  rest.trim();
  long zahl = 0;
  int i = 0;
  while (i < (int)rest.length() && rest[i] >= '0' && rest[i] <= '9') {
    zahl = zahl * 10 + (rest[i] - '0');
    i++;
  }
  return i > 0 ? zahl : -1;
}

// Holt die neue Firmware, wenn der Server eine andere Version anbietet.
// Gibt true zurueck, wenn neu gestartet wurde (dann laeuft dieser Aufruf
// nicht zurueck); false heisst: alles beim Alten, normal weitermachen.
static bool otaPruefen() {
  // Bevorzugt kommt die Firmware von der GitHub-Pages-Seite (OTA_ADRESSE).
  // Klappt das nicht, wird der eigene Server (einst.empfaenger) gefragt.
  String quellen[2] = { String(OTA_ADRESSE), einst.empfaenger };
  String basis, neu, erwartet;
  long groesse = -1;
  bool infoOk = false;

  for (int q = 0; q < 2 && !infoOk; q++) {
    if (quellen[q].length() == 0) continue;
    if (q == 1 && quellen[1] == quellen[0]) continue;

    HTTPClient http;
    WiFiClientSecure sicher;
    WiFiClient klar;
    const String metaUrl = quellen[q] + "/firmware/latest.json";
    if (metaUrl.startsWith("https://")) {
      sicher.setInsecure();  // verschluesselt, ohne Zertifikatspruefung (wie beim Foto)
      http.begin(sicher, metaUrl);
    } else {
      http.begin(klar, metaUrl);
    }
    http.setTimeout(8000);
    int code = http.GET();
    if (code != 200) {
      Serial.printf("OTA: %s/firmware/latest.json antwortet nicht (HTTP %d)\n", quellen[q].c_str(), code);
      http.end();
      continue;
    }
    String json = http.getString();
    http.end();

    neu = jsonWert(json, "version");
    erwartet = jsonWert(json, "sha256");
    groesse = jsonZahl(json, "size");
    if (neu.length() == 0 || erwartet.length() != 64 || groesse <= 0) {
      Serial.println("OTA: Antwort auf die Versionsauskunft ist unvollstaendig.");
      continue;
    }
    basis = quellen[q];
    infoOk = true;
  }
  if (!infoOk) {
    Serial.println("OTA: keine brauchbare Versionsauskunft gefunden.");
    return false;
  }
  if (neu == F(FIRMWARE_VERSION)) {
    Serial.printf("OTA: Firmware ist aktuell (%s).\n", FIRMWARE_VERSION);
    return false;
  }
  if (groesse > 0x1E0000L) {  // groesser als ein App-Speicherplatz (min_spiffs)
    Serial.println("OTA: Datei ist zu gross fuer den Update-Speicher.");
    return false;
  }

  Serial.printf("OTA: neue Firmware %s (bisher %s), %ld Bytes. Lade ...\n",
                neu.c_str(), FIRMWARE_VERSION, groesse);

  const String dateiUrl = basis + "/firmware/vogelhaus.bin";
  HTTPClient dl;
  WiFiClientSecure sicher2;
  WiFiClient klar2;
  if (dateiUrl.startsWith("https://")) {
    sicher2.setInsecure();
    dl.begin(sicher2, dateiUrl);
  } else {
    dl.begin(klar2, dateiUrl);
  }
  dl.setTimeout(15000);
  int code2 = dl.GET();
  if (code2 != 200) {
    Serial.printf("OTA: Datei nicht bekommen (HTTP %d).\n", code2);
    dl.end();
    return false;
  }
  int angekuendigt = dl.getSize();
  if (angekuendigt > 0 && angekuendigt != (int)groesse) {
    Serial.println("OTA: Dateigroesse passt nicht zur Auskunft.");
    dl.end();
    return false;
  }
  if (!Update.begin((size_t)groesse)) {
    Serial.printf("OTA: Update-Speicher laesst sich nicht vorbereiten (%s).\n", Update.errorString());
    dl.end();
    return false;
  }

  psa_crypto_init();
  psa_hash_operation_t hash = PSA_HASH_OPERATION_INIT;
  bool hashOk = (psa_hash_setup(&hash, PSA_ALG_SHA_256) == PSA_SUCCESS);
  uint8_t puffer[1024];
  WiFiClient *strom = dl.getStreamPtr();
  strom->setTimeout(30000);
  size_t geladen = 0;
  bool fehler = !hashOk;
  // HTTPS liefert bei TLS oft nur kleine Stuecke und gelegentlich einen
  // leeren Read, ohne dass die Verbindung defekt ist. Deshalb nicht
  // readBytes() mit sofortigem Abbruch nehmen, sondern Stueck fuer Stueck
  // lesen und kurze Pausen zulaessen.
  unsigned long letzteDaten = millis();
  while (!fehler && geladen < (size_t)groesse) {
    size_t wunsch = (size_t)groesse - geladen;
    if (wunsch > sizeof(puffer)) wunsch = sizeof(puffer);
    size_t n = strom->read(puffer, wunsch);
    if (n == 0) {
      delay(20);
      if (millis() - letzteDaten > 30000) {
        Serial.println("OTA: Keine Daten mehr vom Server.");
        fehler = true;
        break;
      }
      continue;
    }
    letzteDaten = millis();
    if (psa_hash_update(&hash, puffer, n) != PSA_SUCCESS) { fehler = true; break; }
    if (Update.write(puffer, n) != n) { fehler = true; break; }
    geladen += n;
  }
  uint8_t digest[32];
  size_t digestLaenge = 0;
  if (!fehler && psa_hash_finish(&hash, digest, sizeof(digest), &digestLaenge) != PSA_SUCCESS) {
    fehler = true;
  }
  if (fehler) psa_hash_abort(&hash);
  dl.end();

  char istHex[65];
  istHex[0] = 0;
  if (!fehler && digestLaenge == 32) {
    for (int i = 0; i < 32; i++) snprintf(istHex + i * 2, 3, "%02x", digest[i]);
  }

  if (fehler || geladen != (size_t)groesse) {
    Update.abort();
    Serial.printf("OTA: Laden unvollstaendig (%u von %ld Bytes) - nichts geaendert.\n",
                  (unsigned)geladen, groesse);
    return false;
  }
  if (!erwartet.equalsIgnoreCase(istHex)) {
    Update.abort();
    Serial.println("OTA: Pruefsumme passt nicht - nichts installiert.");
    return false;
  }
  if (!Update.end(true)) {
    Serial.printf("OTA: Installieren hat nicht geklappt (%s).\n", Update.errorString());
    return false;
  }
  Serial.println("OTA: Neue Firmware ist installiert. Neustart ...");
  delay(300);
  ESP.restart();
  return true;
}

void schlafenLegen() {
  if (einst.modus == 1) {
    // Warten, bis der Bewegungsmelder wieder "ruhig" ist, sonst wacht der
    // ESP32 sofort wieder auf.
    unsigned long start = millis();
    while (digitalRead(PIR_PIN) == HIGH && millis() - start < 15000) {
      delay(100);
    }
  }

  int minuten = einst.intervall;
  if (einst.modus == 0 && minuten < 1) minuten = 5;  // sonst klingelt die Uhr nie
  if (minuten > 0) {
    esp_sleep_enable_timer_wakeup((uint64_t)minuten * 60ULL * 1000000ULL);
    Serial.printf("Gute Nacht. Naechstes Foto in %d Minuten.\n", minuten);
  } else {
    Serial.println("Gute Nacht. Ich schlafe jetzt und warte auf Bewegung.");
    // Auch ohne PIR-Bewegung einmal am Tag aufwachen: dann kann die Kamera
    // nach neuer Firmware sehen und schickt ein Kontrollfoto.
    esp_sleep_enable_timer_wakeup(12ULL * 3600ULL * 1000000ULL);
    Serial.println("Zusaetzlich wecke ich mich alle 12 Stunden fuer ein Kontrollfoto und Firmware-Update.");
  }
  kameraStromAus();
  Serial.flush();
  delay(100);
  esp_deep_sleep_start();
}

// Dauerbetrieb ohne Tiefschlaf: Die Kamera bleibt wach, vergleicht ihre
// Bilder und schickt bei einer Veraenderung ein Foto. Kehrt nie zurueck.
static void kameraBewegungBetrieb() {
  Serial.println("Bewegungssuche mit der Kamera ist an (Dauerstrom noetig).");
  if (!kameraStarten()) {
    Serial.println("Kamera startet nicht. Neustart in 10 Sekunden.");
    delay(10000);
    ESP.restart();
  }
  if (!wlanVerbinden()) {
    Serial.println("WLAN hat nicht geklappt - ich mache das Einrichtungs-WLAN auf.");
    konfigurationsPortal();  // kehrt nicht zurueck
  }
  otaPruefen();
  konfigServerDauerbetriebVorbereiten();

  unsigned long letztesFoto = 0;
  unsigned long letzterWlanVersuch = 0;
  unsigned long letzteOtaPruefung = millis();

  while (true) {
    konfigServerDauerbetriebBedienen();
    if (WiFi.status() != WL_CONNECTED && millis() - letzterWlanVersuch > 5000) {
      letzterWlanVersuch = millis();
      wlanVerbinden();
    }
    // Im Dauerbetrieb ab und zu (alle 6 Stunden) nach neuer Firmware sehen.
    if (WiFi.status() == WL_CONNECTED && millis() - letzteOtaPruefung > 6UL * 3600UL * 1000UL) {
      letzteOtaPruefung = millis();
      otaPruefen();
    }

    camera_fb_t *fb = esp_camera_fb_get();
    if (!fb) {
      delay(200);
      continue;
    }

    if (!kbRgb) {
      size_t groesse = (size_t)fb->width * fb->height * 3;
      kbRgb = (uint8_t *)ps_malloc(groesse);
      if (!kbRgb) kbRgb = (uint8_t *)malloc(groesse);
      if (!kbRgb) {
        // Zu wenig Speicher (selten, nur bei Platinen ohne PSRAM):
        // kleineres Bild nehmen, dann klappt der Vergleich trotzdem.
        sensor_t *s = esp_camera_sensor_get();
        if (s && fb->width > 320) s->set_framesize(s, FRAMESIZE_QVGA);
        Serial.println("Zu wenig Speicher fuer grosse Bilder - ich nehme kleinere (320 x 240).");
        esp_camera_fb_return(fb);
        delay(500);
        continue;
      }
    }

    if (fmt2rgb888(fb->buf, fb->len, fb->format, kbRgb)) {
      kbRaster(kbRgb, fb->width, fb->height, kbNeu);
      int zellen = kbAltGueltig ? kbGeaenderteZellen(kbNeu) : -1;
      bool pause = (millis() - letztesFoto) < (unsigned long)KB_PAUSE_SEKUNDEN * 1000UL;

      if (kbAltGueltig && !pause && zellen >= KB_MINDESTZELLEN) {
        Serial.printf("Bewegung gesehen (%d Kaestchen) - Foto!\n", zellen);
        esp_camera_fb_return(fb);
        fb = NULL;
        bool ok = fotoSenden();
        Serial.println(ok ? "Foto wurde geschickt!" : "Foto konnte nicht geschickt werden.");
        letztesFoto = millis();
        kbAltGueltig = false;  // naechstes Bild ist der neue Vergleich
      } else {
        memcpy(kbAlt, kbNeu, sizeof(kbAlt));
        kbAltGueltig = true;
      }
    }
    if (fb) esp_camera_fb_return(fb);
    delay(KB_ABSTAND_MS);
  }
}

// --- Einrichtungsseite (WLAN-Konfigurator) ---
static WebServer portalServer(80);
static DNSServer portalDns;
static String wlanOptionen;
static bool ssidInListe = false;
static bool neuStarten = false;
static unsigned long neuStartenAb = 0;

// Zustand vom Firmware-Upload ueber die Einrichtungsseite (manuelles OTA).
static bool otaLaeuft = false;
static bool otaErfolg = false;
static String otaFehler;

static String htmlSicher(const String &text) {
  String r = text;
  r.replace("&", "&amp;");
  r.replace("<", "&lt;");
  r.replace(">", "&gt;");
  r.replace("\"", "&quot;");
  return r;
}

static String konfigSeite(const String &meldung, bool gut) {
  String s;
  s.reserve(5000);
  s += F("<!DOCTYPE html><html lang=\"de\"><head><meta charset=\"utf-8\">"
         "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
         "<title>Vogelhaus einrichten</title><style>"
         "body{font-family:system-ui,-apple-system,\"Segoe UI\",sans-serif;background:#0c1014;color:#eef4f8;margin:0;padding:24px;line-height:1.45}"
         "main{max-width:620px;margin:0 auto}h1{font-size:1.65rem;margin:0 0 6px}"
         "h2{font-size:1.15rem;margin:28px 0 6px}"
         "p.hinweis{color:#b9c9d6;margin:0 0 8px}"
         "label{display:block;margin:16px 0 5px;font-weight:600}"
         "input,select{width:100%;box-sizing:border-box;font-size:1.15rem;padding:12px;border-radius:10px;"
         "border:2px solid #2a3844;background:#101820;color:#eef4f8}"
         "button{margin-top:24px;width:100%;font-size:1.25rem;font-weight:700;padding:15px;border:none;border-radius:10px;background:#1f6feb;color:#fff}"
         ".meldung{background:#3a1d1d;border:2px solid #7a3030;border-radius:10px;padding:10px 14px;margin:12px 0}"
         ".gut{background:#16281c;border-color:#2c5a3a}.klein{color:#9fb2c1;font-size:.95rem;margin:4px 0 0}"
         "button.auge{width:auto;margin-top:8px;padding:9px 14px;font-size:1rem;font-weight:600;background:#24303b;color:#eef4f8}"
         "a.knopf{display:inline-block;margin:10px 0 4px;padding:12px 18px;border-radius:10px;background:#2ea043;color:#fff;text-decoration:none;font-weight:700}"
         "</style></head><body><main><h1>Vogelhaus-Kamera einrichten</h1>");
  // Der rote Hinweis gehoert nur auf die Einrichtungsseite, wenn die Kamera
  // wirklich gerade keinen WLAN-Kontakt hat. Wer die Seite über die IP der
  // Kamera im WLAN öffnet, sieht ihn sonst zu Unrecht.
  if (einst.wlanName.length() > 0 &&
      WiFi.status() != WL_CONNECTED &&
      (WiFi.getMode() & WIFI_STA)) {
    s += F("<p class=\"meldung\">Mit dem gespeicherten WLAN &quot;");
    s += htmlSicher(einst.wlanName);
    s += F("&quot; hat die Verbindung nicht geklappt. Bitte WLAN-Name und Passwort pr&uuml;fen "
           "(2,4 GHz) und neu speichern. Die bisherigen Einstellungen sind noch gespeichert.</p>");
  }
  if (meldung.length()) {
    s += gut ? F("<p class=\"meldung gut\">") : F("<p class=\"meldung\">");
    s += htmlSicher(meldung);
    s += F("</p>");
  }
  s += F("<p class=\"hinweis\">Hier kommt alles rein, was die Kamera wissen muss: WLAN, Server, Name, Ausl&ouml;ser. "
         "Sie merkt es sich und muss daf&uuml;r nie wieder neu bespielt werden.</p>"
         "<p><a class=\"knopf\" href=\"/live\" target=\"_blank\">Live-Bild ansehen</a></p>"
         "<form method=\"post\" action=\"/speichern\">"
         "<label for=\"ssid\">WLAN aus der Liste</label>"
         "<select id=\"ssid\" name=\"ssid\"><option value=\"\">- bitte ausw&auml;hlen -</option>");
  s += wlanOptionen;
  s += F("</select><label for=\"ssid_neu\">... oder WLAN-Name von Hand (falls er oben fehlt)</label>"
         "<input id=\"ssid_neu\" name=\"ssid_neu\" maxlength=\"32\" value=\"");
  if (!ssidInListe && einst.wlanName.length() > 0) s += htmlSicher(einst.wlanName);
  s += F("\">"
         "<label for=\"pass\">WLAN-Passwort (leer lassen = bisheriges Passwort bleibt)</label>"
         "<input id=\"pass\" name=\"pass\" type=\"password\" maxlength=\"64\" value=\"\" autocomplete=\"off\">"
         "<button type=\"button\" class=\"auge\" id=\"pwdKnopf\" onclick=\"pwdZeigen()\">Passwort anzeigen</button>"
         "<label for=\"url\">Server-Adresse</label>"
         "<input id=\"url\" name=\"url\" maxlength=\"120\" placeholder=\"http://192.168.1.23:8000\" value=\"");
  s += htmlSicher(einst.empfaenger);
  s += F("\"><p class=\"klein\">Die Adresse vom Computer, auf dem der Empf&auml;nger l&auml;uft.</p>"
         "<label for=\"haus\">Name vom Vogelhaus</label>"
         "<input id=\"haus\" name=\"haus\" maxlength=\"24\" value=\"");
  s += htmlSicher(einst.haus);
  s += F("\"><label for=\"schluessel\">Ger&auml;teschl&uuml;ssel (nur wenn der Server einen verlangt)</label>"
         "<input id=\"schluessel\" name=\"schluessel\" maxlength=\"80\" value=\"");
  s += htmlSicher(einst.schluessel);
  s += F("\"><label for=\"modus\">Wie soll die Kamera Fotos ausl&ouml;sen?</label>"
         "<select id=\"modus\" name=\"modus\">"
         "<option value=\"0\"");
  if (einst.modus == 0) s += F(" selected");
  s += F(">Zeitausl&ouml;ser: alle X Minuten ein Foto</option><option value=\"1\"");
  if (einst.modus == 1) s += F(" selected");
  s += F(">Bewegungsmelder (PIR an GPIO 13)</option><option value=\"2\"");
  if (einst.modus == 2) s += F(" selected");
  s += F(">Kamera-Bewegungssuche (bleibt wach, braucht USB-Strom)</option></select>"
         "<label for=\"min\">Minuten (Zeitausl&ouml;ser; bei Bewegungsmelder zus&auml;tzlich alle X Minuten ein Kontrollfoto, 0 = aus)</label>"
         "<input id=\"min\" name=\"min\" type=\"number\" min=\"0\" max=\"1440\" value=\"");
  s += String(einst.intervall);
  s += F("\"><button type=\"submit\">Speichern und neu starten</button></form>"
         "<h2>Neue Firmware (OTA)</h2>"
         "<p class=\"klein\">Aktuelle Version: ");
  s += F(FIRMWARE_VERSION);
  s += F(". Die Kamera holt sich neue Firmware auch von selbst vom Server, sobald sie im WLAN ist. "
         "Hier kann man eine Firmware-Datei (.bin) von Hand hochladen, falls das nicht klappt.</p>"
         "<form method=\"post\" action=\"/ota\" enctype=\"multipart/form-data\">"
         "<input type=\"file\" name=\"firmware\" accept=\".bin\" required>"
         "<button type=\"submit\">Firmware hochladen und neu starten</button></form>"
         "<script>"
         "function pwdZeigen(){var f=document.getElementById('pass'),b=document.getElementById('pwdKnopf');"
         "if(f.type==='password'){f.type='text';b.textContent='Passwort verstecken';}"
         "else{f.type='password';b.textContent='Passwort anzeigen';}}"
         "</script>"
         "</main></body></html>");
  return s;
}

static String wlanOptionenBauen() {
  String opt;
  ssidInListe = false;
  int n = WiFi.scanNetworks();
  for (int i = 0; i < n && i < 20; i++) {
    String name = WiFi.SSID(i);
    if (name.length() == 0) continue;
    bool passt = (einst.wlanName.length() > 0 && name == einst.wlanName);
    if (passt) ssidInListe = true;
    opt += F("<option value=\"");
    opt += htmlSicher(name);
    opt += passt ? F("\" selected>") : F("\">");
    opt += htmlSicher(name);
    opt += " (";
    opt += String(WiFi.RSSI(i));
    opt += F(" dBm)</option>");
  }
  WiFi.scanDelete();
  return opt;
}

static bool portalRoutenBereit = false;

// Seiten und Aktionen der Einrichtungsseite anmelden (nur einmal).
static void portalRoutenEinrichten() {
  if (portalRoutenBereit) return;
  portalRoutenBereit = true;

  portalServer.on("/", HTTP_GET, []() {
    portalServer.send(200, "text/html; charset=utf-8", konfigSeite("", false));
  });

  // Live-Bild-Seite: das Bild wird mehrmals pro Sekunde neu geladen.
  portalServer.on("/live", HTTP_GET, []() {
    String seite = F("<!DOCTYPE html><html lang=\"de\"><head><meta charset=\"utf-8\">"
                     "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
                     "<title>Vogelhaus Live-Bild</title><style>"
                     "body{font-family:system-ui,-apple-system,\"Segoe UI\",sans-serif;background:#0c1014;color:#eef4f8;margin:0;padding:20px;text-align:center}"
                     "h1{font-size:1.4rem;margin:0 0 12px}"
                     "img{max-width:100%;height:auto;border-radius:12px;border:2px solid #2a3844;background:#000}"
                     "a{color:#8fc3ff}</style></head><body><h1>Live-Bild der Kamera</h1>"
                     "<img id=\"bild\" alt=\"Live-Bild\"><p id=\"fehler\" class=\"klein\"></p><p><a href=\"/\">&larr; Zur&uuml;ck zur Einrichtung</a></p>"
                     "<script>var b=document.getElementById('bild'),f=document.getElementById('fehler');"
                     "function n(){f.textContent='Warte auf Bild ...';b.src='/live.jpg?t='+Date.now();}"
                     "b.onload=function(){f.textContent='';};"
                     "b.onerror=function(){f.textContent='Kein Bild von der Kamera. Bitte die Seite neu laden.';};"
                     "n();setInterval(n,700);</script></body></html>");
    portalServer.send(200, "text/html; charset=utf-8", seite);
  });

  portalServer.on("/live.jpg", HTTP_GET, []() {
    if (!kameraStarten()) {
      portalServer.send(503, "text/plain; charset=utf-8", "Die Kamera startet nicht.");
      return;
    }
    camera_fb_t *fb = fotoNehmen();
    if (!fb) {
      portalServer.send(503, "text/plain; charset=utf-8", "Kein Bild von der Kamera (auch nach Retry).");
      return;
    }
    portalServer.sendHeader("Cache-Control", "no-store, max-age=0");
    portalServer.setContentLength(fb->len);
    portalServer.send(200, "image/jpeg", "");
    portalServer.sendContent((const char *)fb->buf, fb->len);
    esp_camera_fb_return(fb);
  });

  portalServer.on("/speichern", HTTP_POST, []() {
    String ssid = portalServer.arg("ssid");
    ssid.trim();
    if (ssid.length() == 0) {
      ssid = portalServer.arg("ssid_neu");
      ssid.trim();
    }
    String url = portalServer.arg("url");
    url.trim();
    while (url.endsWith("/")) url.remove(url.length() - 1);

    if (ssid.length() == 0) {
      portalServer.send(200, "text/html; charset=utf-8",
                        konfigSeite("Bitte ein WLAN ausw&auml;hlen oder den Namen eintragen.", false));
      return;
    }
    if (!url.startsWith("http://") && !url.startsWith("https://")) {
      portalServer.send(200, "text/html; charset=utf-8",
                        konfigSeite("Die Server-Adresse muss mit http:// oder https:// anfangen, z. B. http://192.168.1.23:8000", false));
      return;
    }

    einst.wlanName = ssid;
    if (portalServer.arg("pass").length() > 0) einst.wlanPasswort = portalServer.arg("pass");
    einst.empfaenger = url;
    einst.haus = portalServer.arg("haus");
    einst.haus.trim();
    if (einst.haus.length() == 0) einst.haus = String(VOGELHAUS_NAME);
    einst.schluessel = portalServer.arg("schluessel");
    einst.schluessel.trim();
    int modus = portalServer.arg("modus").toInt();
    einst.modus = (modus >= 0 && modus <= 2) ? (uint8_t)modus : 0;
    long min = portalServer.arg("min").toInt();
    if (min < 0) min = 0;
    if (min > 1440) min = 1440;
    einst.intervall = (uint16_t)min;

    if (!einstellungenSpeichern()) {
      portalServer.send(200, "text/html; charset=utf-8",
                        konfigSeite("Speichern hat nicht geklappt (Speicher voll oder defekt). Bitte noch einmal versuchen.", false));
      return;
    }
    Serial.printf("Einstellungen gespeichert: WLAN=\"%s\", Server=%s, Modus=%u, Minuten=%u\n",
                  einst.wlanName.c_str(), einst.empfaenger.c_str(), einst.modus, einst.intervall);
    portalServer.send(200, "text/html; charset=utf-8",
                      konfigSeite("Gespeichert! Die Kamera startet jetzt neu ...", true));
    neuStartenAb = millis() + 1500;
    neuStarten = true;
  });

  // Manuelles OTA: Firmware-Datei aus dem Browser hochladen.
  portalServer.on("/ota", HTTP_POST, []() {
    if (otaErfolg) {
      portalServer.send(200, "text/html; charset=utf-8",
                        konfigSeite("Neue Firmware ist gespeichert. Die Kamera startet jetzt neu ...", true));
      neuStartenAb = millis() + 2000;
      neuStarten = true;
    } else {
      String text = "Hochladen hat nicht geklappt.";
      if (otaFehler.length() > 0) text += " (" + otaFehler + ")";
      portalServer.send(200, "text/html; charset=utf-8", konfigSeite(text, false));
    }
  }, []() {
    HTTPUpload &up = portalServer.upload();
    if (up.status == UPLOAD_FILE_START) {
      Serial.printf("Firmware-Upload startet: %s (%u Bytes)\n", up.filename.c_str(),
                    (unsigned)up.totalSize);
      otaErfolg = false;
      otaFehler = "";
      otaLaeuft = Update.begin(up.totalSize > 0 ? up.totalSize : UPDATE_SIZE_UNKNOWN);
      if (!otaLaeuft) otaFehler = Update.errorString();
    } else if (up.status == UPLOAD_FILE_WRITE) {
      if (otaLaeuft && Update.write(up.buf, up.currentSize) != up.currentSize) {
        otaFehler = Update.errorString();
        otaLaeuft = false;
        Update.abort();
      }
    } else if (up.status == UPLOAD_FILE_END) {
      if (otaLaeuft) {
        if (Update.end(true)) {
          otaErfolg = true;
          Serial.println("Firmware-Upload ok.");
        } else {
          otaFehler = Update.errorString();
        }
      }
      otaLaeuft = false;
    } else if (up.status == UPLOAD_FILE_ABORTED) {
      Update.abort();
      otaLaeuft = false;
      otaFehler = "abgebrochen";
    }
  });

  portalServer.onNotFound([]() {
    portalServer.sendHeader("Location", "/", true);
    portalServer.send(302, "text/plain", "");
  });
}

static void konfigurationsPortal() {
  Serial.println();
  Serial.println("=== Einrichtung: WLAN \"Vogelhaus-Setup\" oeffnen, dann http://192.168.4.1 ===");
  // Im AP-Modus kein WiFi.disconnect()/setSleep() mehr: beides hat auf frisch
  // gestarteten ESP32-CAMs sporadisch einen StoreProhibited in der WiFi-Phy
  // verursacht, bevor die Einrichtungsseite ueberhaupt laeuft.
  WiFi.mode(WIFI_AP_STA);
  WiFi.softAP("Vogelhaus-Setup");
  delay(100);
  Serial.print("Einrichtungs-Adresse: http://");
  Serial.println(WiFi.softAPIP());

  portalDns.start(53, "*", WiFi.softAPIP());
  wlanOptionen = wlanOptionenBauen();
  portalRoutenEinrichten();
  portalServer.begin();

  while (true) {
    serielleEinstellungenLesen();
    portalDns.processNextRequest();
    portalServer.handleClient();
    if (neuStarten && (long)(millis() - neuStartenAb) >= 0) {
      Serial.println("Neu starten ...");
      delay(100);
      ESP.restart();
    }
    delay(2);
  }
}

// Nach dem Einrichten ueber USB: drei Minuten im WLAN erreichbar sein, damit
// man die Einrichtungsseite unter der WLAN-Adresse der Kamera oeffnen kann.
static void konfigFensterImWlan() {
  Serial.println("=== Konfigurationsfenster im WLAN (3 Minuten) ===");
  WiFi.disconnect(true, false);
  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);
  WiFi.begin(einst.wlanName.c_str(), einst.wlanPasswort.c_str());
  unsigned long start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 15000) {
    serielleEinstellungenLesen();
    delay(250);
  }
  if (WiFi.status() != WL_CONNECTED) {
    Serial.println("WLAN hat nicht geklappt - ich mache das Einrichtungs-WLAN auf.");
    konfigurationsPortal();  // kehrt nicht zurueck
  }
  Serial.print("VH-IP ");
  Serial.println(WiFi.localIP());
  portalRoutenEinrichten();
  wlanOptionen = wlanOptionenBauen();
  portalServer.begin();
  Serial.print("Einrichtungsseite unter http://");
  Serial.println(WiFi.localIP());
  neuStarten = false;
  unsigned long ende = millis() + 180000UL;
  while ((long)(millis() - ende) < 0) {
    serielleEinstellungenLesen();
    portalServer.handleClient();
    if (neuStarten && (long)(millis() - neuStartenAb) >= 0) {
      Serial.println("Neu starten ...");
      delay(100);
      ESP.restart();
    }
    delay(2);
  }
  Serial.println("Konfigurationsfenster beendet.");
}

// Im Dauerbetrieb (Kamera-Bewegungssuche) ist die Einrichtungsseite immer
// unter der WLAN-Adresse erreichbar.
static void konfigServerDauerbetriebVorbereiten() {
  WiFi.mode(WIFI_STA);
  portalRoutenEinrichten();
  wlanOptionen = wlanOptionenBauen();
  portalServer.begin();
  Serial.print("Einrichtungsseite jederzeit unter http://");
  Serial.println(WiFi.localIP());
}

static void konfigServerDauerbetriebBedienen() {
  serielleEinstellungenLesen();
  portalServer.handleClient();
  if (neuStarten && (long)(millis() - neuStartenAb) >= 0) {
    Serial.println("Neu starten ...");
    delay(100);
    ESP.restart();
  }
}

void setup() {
  bootNummer++;
  Serial.begin(115200);
  delay(200);
  Serial.println();
  Serial.printf("=== Vogelhaus-Kamera startet (Start Nr. %lu) ===\n", (unsigned long)bootNummer);

  // Zwei Sekunden lang auf "VH-KONFIG" ueber das USB-Kabel hoeren, damit man
  // die Einrichtungsseite auch spaeter noch oeffnen kann (Reset + Knopf).
  if (!konfigFenster) {
    unsigned long hoerStart = millis();
    while (millis() - hoerStart < 2000) {
      serielleEinstellungenLesen();
      delay(10);
    }
  }

  einstellungenLaden();
  Serial.printf("Modus: %u, Intervall: %u Minuten, WLAN: %s\n",
                einst.modus, einst.intervall, einst.wlanName.c_str());

  if (einst.wlanName.length() == 0) {
    Serial.println("Noch kein WLAN eingerichtet.");
    konfigurationsPortal();  // kehrt nicht zurueck
  }

  if (konfigFenster) {
    konfigFenster = false;
    konfigFensterImWlan();
    Serial.println("Konfigurationsfenster vorbei - weiter wie immer.");
    ESP.restart();
  }

  if (einst.modus == 2) {
    kameraBewegungBetrieb();  // bleibt wach, kein Tiefschlaf
  }

  // War es der Bewegungsmelder oder ein Neustart?
  esp_sleep_wakeup_cause_t grund = esp_sleep_get_wakeup_cause();
  bool istTeststart = (grund != ESP_SLEEP_WAKEUP_EXT0 && grund != ESP_SLEEP_WAKEUP_TIMER);
  Serial.printf("Aufwachgrund: %d %s\n", (int)grund, istTeststart ? "(Testfoto)" : "");

  if (einst.modus == 1) {
    // Der Bewegungsmelder wird als Weckquelle eingerichtet.
    pinMode(PIR_PIN, INPUT_PULLDOWN);
    esp_sleep_enable_ext0_wakeup(PIR_PIN, 1);
  }

  blitzVorbereiten();

  if (!kameraStarten()) {
    Serial.println("Kamera antwortet nicht. Ich schalte sie ab und versuche es in 1 Minute nochmal.");
    kameraStromAus();
    esp_sleep_enable_timer_wakeup(60ULL * 1000000ULL);
    esp_deep_sleep_start();
  }

  // Bei PIR-Ausloesung kurz warten, damit das Bild nicht verwackelt ist.
  if (!istTeststart && einst.modus == 1) delay(400);

  bool wlanOk = wlanVerbinden();
  if (!wlanOk) {
    Serial.println("WLAN hat nicht geklappt - ich mache das Einrichtungs-WLAN auf.");
    konfigurationsPortal();  // kehrt nicht zurueck
  }
  otaPruefen();  // falls der Server eine neue Firmware hat; startet dann neu
  delay(300);
  bool fotoOk = fotoSenden();
  Serial.println(fotoOk ? "Foto wurde geschickt!" : "Foto konnte nicht geschickt werden.");

  WiFi.disconnect(true);
  schlafenLegen();
}

void loop() {
  // Wird nie erreicht: nach dem Foto geht der ESP32 in den Tiefschlaf
  // (oder arbeitet im Dauerbetrieb in kameraBewegungBetrieb()).
}
