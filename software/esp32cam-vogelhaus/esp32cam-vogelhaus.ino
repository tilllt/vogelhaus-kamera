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

void setup() {
  bootNummer++;
  Serial.begin(115200);
  delay(200);
  Serial.println();
  Serial.printf("=== Vogelhaus-Kamera startet (Start Nr. %lu) ===\n", (unsigned long)bootNummer);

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
