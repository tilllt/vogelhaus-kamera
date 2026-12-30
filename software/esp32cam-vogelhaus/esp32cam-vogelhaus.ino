/*
 * Vogelhaus-Kamera fuer ESP32-CAM (AI Thinker)
 * --------------------------------------------
 * Was macht dieses Programm?
 *   1. Der ESP32-CAM schlaeft und wartet auf den Bewegungsmelder (PIR).
 *   2. Meldet der Bewegungsmelder "Bewegung", wacht der ESP32-CAM auf.
 *   3. Er macht ein Foto und schickt es per WLAN an den Empfaenger
 *      (empfaenger.py auf einem Computer im selben WLAN).
 *   4. Danach schlaeft er wieder und spart Strom.
 *
 * Beim Einschalten oder Neustart macht er sofort ein Testfoto.
 *
 * Hardware:
 *   - ESP32-CAM "AI Thinker" (mit Kamera, 5 V Versorgung)
 *   - Bewegungsmelder HC-SR501: VCC an 5V, GND an GND, OUT an GPIO 13
 *
 * Diese Datei gehoert in einen Ordner namens "esp32cam-vogelhaus",
 * zusammen mit deiner config.h.
 */

#include <WiFi.h>
#include <WiFiClientSecure.h>
#include <HTTPClient.h>
#include <esp_camera.h>
#include "config.h"

// Ohne Bewegungsmelder starten? In config.h PIR_VORHANDEN auf 0 setzen.
// Fehlt die Angabe, ist der Bewegungsmelder da (so war es zuerst gedacht).
#ifndef PIR_VORHANDEN
#define PIR_VORHANDEN 1
#endif

// Bewegungssuche mit der Kamera? In config.h KAMERA_BEWEGUNG auf 1 setzen.
// dann bleibt die Kamera wach und vergleicht ihre Bilder fortlaufend.
#ifndef KAMERA_BEWEGUNG
#define KAMERA_BEWEGUNG 0
#endif
#if KAMERA_BEWEGUNG
#include <img_converters.h>
#endif

// Wie viele Minuten schlaeft die Kamera bis zum naechsten Foto?
// Mit Bewegungsmelder: nur der eingeplante Kontrollabstand (darf 0 sein).
// Ohne Bewegungsmelder: der Zeitausloeser, mindestens 5 Minuten.
static int schlafMinuten() {
#if PIR_VORHANDEN
  return KONTROLLFOTO_ALLE_MINUTEN;
#else
#if (KONTROLLFOTO_ALLE_MINUTEN > 0)
  return KONTROLLFOTO_ALLE_MINUTEN;
#else
  return 5;
#endif
#endif
}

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

#if KAMERA_BEWEGUNG
// --- Einstellungen fuer die Bewegungssuche mit der Kamera ---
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
#endif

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

bool kameraStarten() {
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
  config.fb_count     = 1;
  config.grab_mode    = CAMERA_GRAB_LATEST;

  if (psramFound()) {
    config.frame_size   = FRAMESIZE_SVGA;   // 800 x 600 Pixel
    config.fb_location  = CAMERA_FB_IN_PSRAM;
  } else {
    config.frame_size   = FRAMESIZE_VGA;    // 640 x 480 Pixel
    config.fb_location  = CAMERA_FB_IN_DRAM;
  }

  esp_err_t err = esp_camera_init(&config);
  if (err != ESP_OK) {
    Serial.printf("Kamera startet nicht (Fehler 0x%x)\n", err);
    return false;
  }
  return true;
}

bool wlanVerbinden() {
  Serial.printf("Verbinde mit WLAN \"%s\" ...\n", WLAN_NAME);
  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);
  WiFi.begin(WLAN_NAME, WLAN_PASSWORT);

  unsigned long start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 20000) {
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

bool fotoSenden() {
  camera_fb_t *fb = esp_camera_fb_get();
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
    String url = String(EMPFAENGER_Adresse) + "/foto?haus=" + String(VOGELHAUS_NAME);
    if (url.startsWith("https://")) {
      secure.setInsecure();  // verschluesselt, ohne Zertifikatspruefung (fuer den Einstieg)
      http.begin(secure, url);
    } else {
      http.begin(plain, url);
    }
    http.setTimeout(20000);
    http.addHeader("Content-Type", "image/jpeg");
    http.addHeader("X-Vogelhaus", String(VOGELHAUS_NAME));
    if (strlen(GERAET_SCHLUESSEL) > 0) {
      http.addHeader("X-Geraet-Schluessel", GERAET_SCHLUESSEL);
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

void schlafenLegen(bool mitZeitwecker) {
#if PIR_VORHANDEN
  // Warten, bis der Bewegungsmelder wieder "ruhig" ist, sonst wacht der
  // ESP32 sofort wieder auf.
  unsigned long start = millis();
  while (digitalRead(PIR_PIN) == HIGH && millis() - start < 15000) {
    delay(100);
  }
#else
  (void)mitZeitwecker;
#endif

  // Optional: nach der Uhrzeit spaeter noch ein Foto (ohne PIR: immer).
  int minuten = schlafMinuten();
  if (mitZeitwecker && minuten > 0) {
    esp_sleep_enable_timer_wakeup((uint64_t)minuten * 60ULL * 1000000ULL);
    Serial.printf("Gute Nacht. Naechstes Foto in %d Minuten.\n", minuten);
  } else {
    Serial.println("Gute Nacht. Ich schlafe jetzt und warte auf Bewegung.");
  }
  Serial.flush();
  delay(100);
  esp_deep_sleep_start();
}

#if KAMERA_BEWEGUNG
// Dauerbetrieb ohne Tiefschlaf: Die Kamera bleibt wach, vergleicht ihre
// Bilder und schickt bei einer Veraenderung ein Foto. Kehrt nie zurueck.
static void kameraBewegungBetrieb() {
  Serial.println("Bewegungssuche mit der Kamera ist an (Dauerstrom noetig).");
  if (!kameraStarten()) {
    Serial.println("Kamera startet nicht. Neustart in 10 Sekunden.");
    delay(10000);
    ESP.restart();
  }
  if (!wlanVerbinden()) Serial.println("WLAN fehlt - ich probiere es gleich nochmal.");

  unsigned long letztesFoto = 0;
  unsigned long letzterWlanVersuch = 0;

  while (true) {
    if (WiFi.status() != WL_CONNECTED && millis() - letzterWlanVersuch > 5000) {
      letzterWlanVersuch = millis();
      wlanVerbinden();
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
#endif

void setup() {
  bootNummer++;
  Serial.begin(115200);
  delay(200);
  Serial.println();
  Serial.printf("=== Vogelhaus-Kamera startet (Start Nr. %lu) ===\n", (unsigned long)bootNummer);

#if KAMERA_BEWEGUNG
  kameraBewegungBetrieb();  // bleibt wach, kein Tiefschlaf
#endif

  // War es der Bewegungsmelder oder ein Neustart?
  esp_sleep_wakeup_cause_t grund = esp_sleep_get_wakeup_cause();
  bool istTeststart = (grund != ESP_SLEEP_WAKEUP_EXT0 && grund != ESP_SLEEP_WAKEUP_TIMER);
  Serial.printf("Aufwachgrund: %d %s\n", (int)grund, istTeststart ? "(Testfoto)" : "");

#if PIR_VORHANDEN
  // Der Bewegungsmelder wird als Weckquelle eingerichtet.
  pinMode(PIR_PIN, INPUT_PULLDOWN);
  esp_sleep_enable_ext0_wakeup(PIR_PIN, 1);
#else
  Serial.println("Kein Bewegungsmelder eingestellt (PIR_VORHANDEN 0) - ich arbeite mit der Uhr.");
#if (KONTROLLFOTO_ALLE_MINUTEN == 0)
  Serial.println("Hinweis: KONTROLLFOTO_ALLE_MINUTEN ist 0 - ich nehme 5 Minuten.");
#endif
#endif

  blitzVorbereiten();

  if (!kameraStarten()) {
    Serial.println("Kamera kaputt oder falsch angeschlossen. Ich versuche es in 1 Minute nochmal.");
    esp_sleep_enable_timer_wakeup(60ULL * 1000000ULL);
    esp_deep_sleep_start();
  }

  // Bei PIR-Ausloesung kurz warten, damit das Bild nicht verwackelt ist.
  if (!istTeststart) delay(400);

  bool wlanOk = wlanVerbinden();
  if (wlanOk) {
    delay(300);
    bool fotoOk = fotoSenden();
    Serial.println(fotoOk ? "Foto wurde geschickt!" : "Foto konnte nicht geschickt werden.");
  }

  // Bei WLAN-Problemen nach 1 Minute noch einmal probieren.
  if (!wlanOk) {
    Serial.println("Kein WLAN. Ich probiere es in 1 Minute nochmal.");
    esp_sleep_enable_timer_wakeup(60ULL * 1000000ULL);
    esp_deep_sleep_start();
  }

  // Nach einem Fehler beim Senden ebenfalls in einer Minute nochmal.
  // (Hier vereinfacht: wir schlafen normal weiter.)

  WiFi.disconnect(true);
  schlafenLegen(true);
}

void loop() {
  // Wird nie erreicht: nach dem Foto geht der ESP32 in den Tiefschlaf.
}
