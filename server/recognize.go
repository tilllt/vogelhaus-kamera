package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Vorschlag ist das Ergebnis einer automatischen Artbestimmung.
type Vorschlag struct {
	Art               string
	Wissenschaftlich  string
	Konfidenz         float64
	Quelle            string
}

type Erkenner interface {
	Name() string
	Erkenne(ctx context.Context, jpeg []byte) (Vorschlag, error)
}

// BYOKEinstellungen sind die in der Verwaltung gepflegten Werte.
type BYOKEinstellungen struct {
	Anbieter       string // "openai" | "inaturalist"
	OpenAIBasisURL string
	OpenAIModell   string
	OpenAIKey      string
	OpenAIKeyQuelle string // "verwaltung" | "umgebung" | ""
	INatToken      string
	INatTokenQuelle string
}

func (e *Erkennung) Einstellungen() BYOKEinstellungen {
	erg := BYOKEinstellungen{
		Anbieter: e.anbieterOderStandard(),
		OpenAIBasisURL: e.K.OpenAIBasisURL,
		OpenAIModell:   e.K.OpenAIModell,
		OpenAIKey:      e.K.OpenAIKey,
		OpenAIKeyQuelle: quelle(e.K.OpenAIKey != "", "umgebung"),
		INatToken:      e.K.INatToken,
		INatTokenQuelle: quelle(e.K.INatToken != "", "umgebung"),
	}
	if v, ok, _ := e.Store.EinstellungHolen("erkennung.openai.basis_url"); ok && strings.TrimSpace(v) != "" {
		erg.OpenAIBasisURL = v
	}
	if v, ok, _ := e.Store.EinstellungHolen("erkennung.openai.modell"); ok && strings.TrimSpace(v) != "" {
		erg.OpenAIModell = v
	}
	if v, ok, _ := e.Store.EinstellungHolen("erkennung.openai.key"); ok {
		if klar, err := Entschluesseln(e.Schluessel, v); err == nil && klar != "" {
			erg.OpenAIKey = klar
			erg.OpenAIKeyQuelle = "verwaltung"
		}
	}
	if v, ok, _ := e.Store.EinstellungHolen("erkennung.inaturalist.token"); ok {
		if klar, err := Entschluesseln(e.Schluessel, v); err == nil && klar != "" {
			erg.INatToken = klar
			erg.INatTokenQuelle = "verwaltung"
		}
	}
	return erg
}

func quelle(da bool, name string) string {
	if da {
		return name
	}
	return ""
}

func (e *Erkennung) anbieterOderStandard() string {
	if v, ok, _ := e.Store.EinstellungHolen("erkennung.anbieter"); ok && (v == "openai" || v == "inaturalist") {
		return v
	}
	if e.K.INatToken != "" && e.K.OpenAIKey == "" {
		return "inaturalist"
	}
	if e.K.OpenAIKey != "" {
		return "openai"
	}
	return "openai"
}

// ErkennerFuer baut den Erkenner fuer die aktuellen Einstellungen.
func (e *Erkennung) ErkennerFuer() (Erkenner, error) {
	byok := e.Einstellungen()
	switch byok.Anbieter {
	case "inaturalist":
		if byok.INatToken == "" {
			return nil, errors.New("kein iNaturalist-Token hinterlegt (Verwaltung oder Umgebung)")
		}
		return &INatErkenner{Token: byok.INatToken, BasisURL: e.K.INatBasisURL}, nil
	case "openai":
		if byok.OpenAIKey == "" {
			return nil, errors.New("kein OpenAI-Schluessel hinterlegt (Verwaltung oder Umgebung)")
		}
		if byok.OpenAIModell == "" {
			return nil, errors.New("kein Modellname gesetzt")
		}
		return &OpenAIErkenner{BasisURL: byok.OpenAIBasisURL, Modell: byok.OpenAIModell, Key: byok.OpenAIKey}, nil
	default:
		return nil, fmt.Errorf("unbekannter Anbieter %q", byok.Anbieter)
	}
}

// --- OpenAI-kompatibler Bildanbieter (BYOK) -------------------------------

type OpenAIErkenner struct {
	BasisURL string
	Modell   string
	Key      string
}

const bestimmungsAuftrag = `Du bist Ornithologin/Ornithologe. Bestimme den Vogel auf dem Foto so genau wie möglich.
Antworte NUR mit einem JSON-Objekt, ohne weitere Texte:
{"art":"deutscher Artname oder leer","wissenschaftlich":"lateinischer Name oder leer","sicherheit":Zahl zwischen 0 und 1}
Wenn kein Vogel auf dem Foto ist, setze "art" auf "" und "sicherheit" auf 0.`

func (o *OpenAIErkenner) Name() string { return "openai" }

func (o *OpenAIErkenner) Erkenne(ctx context.Context, jpegBytes []byte) (Vorschlag, error) {
	datenURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes)
	anfrage := map[string]any{
		"model":       o.Modell,
		"temperature": 0.1,
		"messages": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "text", "text": bestimmungsAuftrag},
					map[string]any{"type": "image_url", "image_url": map[string]any{"url": datenURL}},
				},
			},
		},
	}
	roh, _ := json.Marshal(anfrage)
	ziel := strings.TrimRight(o.BasisURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ziel, bytes.NewReader(roh))
	if err != nil {
		return Vorschlag{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.Key)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Vorschlag{}, fmt.Errorf("Anfrage an %s: %w", ziel, err)
	}
	defer resp.Body.Close()
	antwort, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Vorschlag{}, fmt.Errorf("Anbieter antwortet HTTP %d: %s", resp.StatusCode, kuerzen(string(antwort), 300))
	}

	var oa struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(antwort, &oa); err != nil {
		return Vorschlag{}, fmt.Errorf("Antwort unlesbar: %w", err)
	}
	if oa.Error != nil {
		return Vorschlag{}, fmt.Errorf("Anbieter meldet: %s", oa.Error.Message)
	}
	if len(oa.Choices) == 0 {
		return Vorschlag{}, errors.New("Anbieter hat keine Antwort geliefert")
	}
	text := inhaltAlsText(oa.Choices[0].Message.Content)
	v := bestimmungAusText(text)
	v.Quelle = "openai"
	return v, nil
}

// inhaltAlsText holt Text aus einem content-Feld, das String oder eine Liste von Teilen sein kann.
func inhaltAlsText(roh json.RawMessage) string {
	var s string
	if json.Unmarshal(roh, &s) == nil {
		return s
	}
	var teile []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(roh, &teile) == nil {
		var b strings.Builder
		for _, t := range teile {
			b.WriteString(t.Text)
		}
		return b.String()
	}
	return ""
}

// bestimmungAusText liest das JSON-Objekt aus der Modellantwort.
func bestimmungAusText(text string) Vorschlag {
	t := strings.TrimSpace(text)
	t = strings.TrimPrefix(t, "```json")
	t = strings.TrimPrefix(t, "```")
	t = strings.TrimSuffix(t, "```")
	anfang, ende := strings.Index(t, "{"), strings.LastIndex(t, "}")
	if anfang < 0 || ende <= anfang {
		return Vorschlag{}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(t[anfang:ende+1]), &m); err != nil {
		return Vorschlag{}
	}
	v := Vorschlag{
		Art:              strings.TrimSpace(zuText(m["art"])),
		Wissenschaftlich: strings.TrimSpace(zuText(m["wissenschaftlich"])),
	}
	switch k := m["sicherheit"].(type) {
	case float64:
		v.Konfidenz = k
	case string:
		if f, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(k, ",", "."), "%", ""), 64); err == nil {
			v.Konfidenz = f
		}
	}
	if v.Konfidenz > 1 {
		v.Konfidenz = v.Konfidenz / 100
	}
	if v.Konfidenz < 0 {
		v.Konfidenz = 0
	}
	if v.Konfidenz > 1 {
		v.Konfidenz = 1
	}
	return v
}

func zuText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// --- iNaturalist Computer Vision (BYOK: eigener API-Token) ----------------

type INatErkenner struct {
	Token    string
	BasisURL string
}

func (i *INatErkenner) Name() string { return "inaturalist" }

func (i *INatErkenner) Erkenne(ctx context.Context, jpegBytes []byte) (Vorschlag, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("image", "vogel.jpg")
	if err != nil {
		return Vorschlag{}, err
	}
	if _, err := fw.Write(jpegBytes); err != nil {
		return Vorschlag{}, err
	}
	if err := mw.Close(); err != nil {
		return Vorschlag{}, err
	}
	ziel := strings.TrimRight(i.BasisURL, "/") + "/v1/computervision/score_image?locale=de"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ziel, &buf)
	if err != nil {
		return Vorschlag{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+i.Token)
	req.Header.Set("User-Agent", "vogelhaus-kamera/1.0 (self-hosted; Go)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Vorschlag{}, fmt.Errorf("Anfrage an iNaturalist: %w", err)
	}
	defer resp.Body.Close()
	antwort, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Vorschlag{}, errors.New("iNaturalist lehnt den Token ab (401). Der API-Token gilt 24 Stunden – neuen holen.")
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		return Vorschlag{}, fmt.Errorf("iNaturalist konnte das Bild nicht pruefen (HTTP %d): %s", resp.StatusCode, kuerzen(string(antwort), 200))
	default:
		return Vorschlag{}, fmt.Errorf("iNaturalist antwortet HTTP %d: %s", resp.StatusCode, kuerzen(string(antwort), 200))
	}

	var ia struct {
		Results []struct {
			CombinedScore float64 `json:"combined_score"`
			Taxon         struct {
				Name                string `json:"name"`
				PreferredCommonName string `json:"preferred_common_name"`
			} `json:"taxon"`
		} `json:"results"`
	}
	if err := json.Unmarshal(antwort, &ia); err != nil {
		return Vorschlag{}, fmt.Errorf("iNaturalist-Antwort unlesbar: %w", err)
	}
	if len(ia.Results) == 0 {
		return Vorschlag{Quelle: "inaturalist"}, nil
	}
	erste := ia.Results[0]
	return Vorschlag{
		Art:              erste.Taxon.PreferredCommonName,
		Wissenschaftlich: erste.Taxon.Name,
		Konfidenz:        erste.CombinedScore,
		Quelle:           "inaturalist",
	}, nil
}

func kuerzen(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// --- Hintergrund-Arbeit ---------------------------------------------------

type Erkennung struct {
	K          Konfig
	Store      *Store
	Schluessel []byte
	queue      chan int64
}

func ErkennungNeu(k Konfig, store *Store) *Erkennung {
	return &Erkennung{K: k, Store: store, Schluessel: SchluesselAbgeleitet(k.SessionSecret), queue: make(chan int64, 256)}
}

func (e *Erkennung) Starte(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case id := <-e.queue:
				e.bearbeite(ctx, id)
			case <-ticker.C:
				_ = e.Store.SitzungenAufraeumen(ctx)
			}
		}
	}()
}

// Anstossen stellt ein Foto in die Warteschlange (ohne zu blockieren).
func (e *Erkennung) Anstossen(id int64) {
	select {
	case e.queue <- id:
	default:
		log.Printf("Erkennungs-Warteschlange voll, Foto %d bleibt offen", id)
	}
}

func (e *Erkennung) bearbeite(ctx context.Context, id int64) {
	erk, err := e.ErkennerFuer()
	if err != nil {
		_ = e.Store.FotoFehlerSetzen(ctx, id, "kein_anbieter", err.Error())
		return
	}
	foto, err := e.Store.FotoNachID(ctx, id)
	if err != nil || foto == nil {
		return
	}
	daten, err := os.ReadFile(e.K.BilderPfad() + "/" + foto.Datei)
	if err != nil {
		_ = e.Store.FotoFehlerSetzen(ctx, id, "fehler", "Bilddatei nicht lesbar: "+err.Error())
		return
	}
	ctx2, abbrechen := context.WithTimeout(ctx, 90*time.Second)
	defer abbrechen()
	v, err := erk.Erkenne(ctx2, daten)
	if err != nil {
		log.Printf("Erkennung Foto %d fehlgeschlagen: %v", id, err)
		_ = e.Store.FotoFehlerSetzen(ctx, id, "fehler", kuerzen(err.Error(), 300))
		return
	}
	if v.Art == "" && v.Wissenschaftlich == "" {
		_ = e.Store.FotoFehlerSetzen(ctx, id, "ohne_treffer", "Kein Vogel erkannt ("+erk.Name()+")")
		return
	}
	if err := e.Store.FotoArtSetzen(ctx, id, v.Art, v.Wissenschaftlich, v.Konfidenz, v.Quelle, "vorschlag"); err != nil {
		log.Printf("Vorschlag speichern: %v", err)
	}
}

// TestBild erzeugt ein kleines graues JPEG, wenn beim Verbindungstest kein Bild vorliegt.
func TestBild() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{120, 130, 120, 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 70})
	return b.Bytes()
}
