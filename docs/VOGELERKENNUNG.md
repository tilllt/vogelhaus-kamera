# Vogel-Erkennung: geprüfte Wege und BYOK

Stand: 30.12.2026. Geprüft mit echten Aufrufen gegen die öffentlichen
Schnittstellen (soweit ohne Konto möglich); Quellen unten.

## Was der Server macht

Der Server kennt zwei Wege, die in der Verwaltung umgeschaltet werden. Beide
sind **BYOK** („bring your own key“): Es gibt keine mitgelieferten Schlüssel,
jede Installation braucht eigene. Gespeichert werden Schlüssel AES-GCM-
verschlüsselt (Schlüssel aus `SESSION_SECRET` abgeleitet); in der Oberfläche
steht nur „…letzte4zeichen“. Ausgangswerte können auch aus der Umgebung
kommen (`OPENAI_API_KEY`, `INATURALIST_TOKEN`); ein in der Verwaltung
gespeicherter Wert hat Vorrang.

## 1. OpenAI-kompatibler Bilddienst

- Aufruf: `POST {Basis-URL}/chat/completions` mit `model` und einer Nachricht,
  die Text + Bild (Base64-Data-URL) enthält; Antwort-JSON mit
  `choices[0].message.content`, darin ein JSON-Objekt mit Art, wissenschaftlichem
  Namen und Sicherheit.
- Funktioniert mit jedem Anbieter, der dieses Format spricht (OpenAI,
  OpenRouter, Mistral, Groq …). Basis-URL und Modell sind frei einstellbar,
  der Schlüssel kommt aus dem eigenen Konto.
- Kosten und Bedingungen richten sich nach dem gewählten Anbieter; der Server
  kennt keine Preise und rechnet nichts ab.
- Prompt erlaubt „kein Vogel“ (leere Art, Sicherheit 0); solche Antworten
  landen sichtbar als „kein Vogel erkannt“ am Foto.

## 2. iNaturalist Computer Vision

- Endpunkt: `POST https://api.inaturalist.org/v1/computervision/score_image`
  (multipart, Feld `image`), Antwort `results[]` mit `taxon.name`,
  `taxon.preferred_common_name`, `combined_score`.
- **Braucht Anmeldung:** ohne Token antwortet der Endpunkt mit `401`
  (`JWT is missing or invalid`). Den Token (JWT, 24 Stunden gültig) holt man
  angemeldet unter <https://www.inaturalist.org/users/api_token>.
- Der Token muss regelmäßig erneuert werden – der Server meldet einen
  abgelaufenen Token als klaren Fehler am Foto bzw. beim Verbindungstest.
- Laut API-Beschreibung: Drosselung bei 100 Anfragen/Minute (erbeten sind
  höchstens 60/Minute und unter 10.000/Tag). Für ein Vogelhaus mit ein paar
  Fotos am Tag reicht das dicke.
- Reine Taxonomie-Suche ohne Anmeldung (für Nachschlagen von Namen):
  `GET https://api.inaturalist.org/v1/taxa?q=Amsel&locale=de` – am 30.12.2026
  mit HTTP 200 geprüft (liefert `Turdus merula` usw.).
- Die öffentlich herunterladbare Modell-Fassung von iNaturalist hat nur rund
  500 Arten; die volle Erkennung (über 120.000 Taxa) gibt es nur über den
  Dienst, nicht als Download. Deshalb ist die API der praktikable Weg.

## Andere geprüfte Möglichkeiten (nicht eingebaut)

| Dienst | Was es ist | Warum nicht eingebaut |
|--------|-----------|----------------------|
| eBird API 2.0 | Beobachtungsdaten und Taxonomie, API-Schlüssel nötig | erkennt keine Bilder; nur Beobachtungen/Artenlisten |
| Nuthatch API | Arten-Datenbank (Name, Bild, Status), Schlüssel nötig | keine Bilderkennung |
| Nyckel „Bird Identifier“ | vortrainierter Klassifikator, 525-Arten-Datensatz, eigener Schlüssel pro Funktion | kostenloses Kontingent begrenzt, Ergebnis nur ein Label; als weiterer Anbieter nachrüstbar |
| Roboflow-Modelle | Objekterkennung „Bird Detection“, API-Schlüssel | meist nur „Vogel ja/nein“ oder wenige Arten, Modellabhängig |
| Zyla „Bird Detection API“ | kommerzielle Vermittlung | Kosten/Aktualität unklar, kein freier Einstieg |
| Merlin Bird ID (Cornell) | sehr gute App für Bild und Stimme | keine öffentliche API für Dritte |
| BirdNET / BirdNET-Go | akustische Erkennung (Stimmen), lokal lauffähig | braucht Mikrofon statt Foto; eigene Ergänzung |

## Quellen

- iNaturalist API v1: <https://api.inaturalist.org/v1/docs/>
- iNaturalist Computer Vision (Hinweise zu Token-Pflicht, Grenzen, Modell):
  <https://www.inaturalist.org/pages/computer_vision_demo>,
  <https://forum.inaturalist.org/>
- iNaturalist API-Token: <https://www.inaturalist.org/users/api_token>
- eBird API 2.0: <https://documenter.getpostman.com/view/664302/S1ENwy59>
- Nuthatch API: <https://nuthatch.lastelm.software/>
- Nyckel Bird Identifier: <https://www.nyckel.com/pretrained-classifiers/bird-identifier/>
- OpenRouter/OpenAI-kompatible Chat-API: Anbieter-Dokumentation
