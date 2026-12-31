package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html static/*
var webDateien embed.FS

type App struct {
	K          Konfig
	Store      *Store
	Auth       *Auth
	Erkennung  *Erkennung
	Templates  map[string]*template.Template
	Mux        *http.ServeMux
}

func AppNeu(ctx context.Context, k Konfig) (*App, error) {
	store, err := StoreOeffnen(k.DBpfad())
	if err != nil {
		return nil, err
	}
	auth, err := AuthEinrichten(ctx, k, store)
	if err != nil {
		store.Schliessen()
		return nil, err
	}
	k.OIDCScopes = auth.K.OIDCScopes
	a := &App{K: k, Store: store, Auth: auth, Erkennung: ErkennungNeu(k, store)}
	if err := a.templatesLaden(); err != nil {
		store.Schliessen()
		return nil, err
	}
	a.Routen()
	return a, nil
}

func (a *App) templatesLaden() error {
	a.Templates = map[string]*template.Template{}
	seiten := []string{"galerie", "foto", "verwaltung"}
	for _, s := range seiten {
		t, err := template.New("layout").Funcs(bildFuncs).ParseFS(webDateien,
			"templates/layout.html", "templates/"+s+".html")
		if err != nil {
			return fmt.Errorf("Vorlage %s: %w", s, err)
		}
		a.Templates[s] = t
	}
	// Der Fernseher hat eigene, vollstaendige Seiten ohne die normale Kopfzeile.
	for _, s := range []string{"tv", "tv_anmelden"} {
		t, err := template.New("layout").Funcs(bildFuncs).ParseFS(webDateien, "templates/"+s+".html")
		if err != nil {
			return fmt.Errorf("Vorlage %s: %w", s, err)
		}
		a.Templates[s] = t
	}
	return nil
}

var bildFuncs = template.FuncMap{
	"datum": func(t time.Time) string { return t.Local().Format("02.01.2006 15:04") },
	"datumkurz": func(t time.Time) string { return t.Local().Format("02.01. 15:04") },
	"prozent": func(f float64) string { return strconv.Itoa(int(f*100 + 0.5)) + " %" },
	"kb": func(n int64) string { return fmt.Sprintf("%d kB", (n+512)/1024) },
	"statusText": func(f Foto) string {
		switch f.ArtStatus {
		case "vorschlag":
			return "Vorschlag"
		case "bestaetigt":
			return "bestätigt"
		case "fehler":
			return "Erkennung fehlgeschlagen"
		case "kein_anbieter":
			return "kein Erkennungsdienst eingerichtet"
		case "ohne_treffer":
			return "kein Vogel erkannt"
		default:
			return "noch nicht erkannt"
		}
	},
	"artAnzeige": func(f Foto) string {
		if f.Art != "" {
			return f.Art
		}
		if f.ArtWiss != "" {
			return f.ArtWiss
		}
		return "unbestimmt"
	},
}

func (a *App) Routen() {
	m := http.NewServeMux()
	a.Mux = m
	m.HandleFunc("GET /{$}", a.Auth.MitAnmeldung(a.Galerie))
	m.HandleFunc("GET /foto/{id}", a.Auth.MitAnmeldung(a.FotoSeite))
	m.HandleFunc("GET /bild/{id}", a.Auth.MitAnmeldung(a.BildAusliefern))
	m.HandleFunc("POST /foto/{id}/art", a.Auth.MitAnmeldung(a.FotoArtSpeichern))
	m.HandleFunc("POST /foto/{id}/erkennen", a.Auth.MitAnmeldung(a.FotoErkennen))
	m.HandleFunc("POST /foto/{id}/loeschen", a.Auth.MitAdmin(a.FotoLoeschen))
	m.HandleFunc("POST /foto", a.FotoHochladen)
	m.HandleFunc("GET /api/fotos", a.Auth.MitAnmeldung(a.APIFotos))
	m.HandleFunc("GET /verwaltung", a.Auth.MitAdmin(a.Verwaltung))
	m.HandleFunc("POST /verwaltung/erkennung", a.Auth.MitAdmin(a.VerwaltungSpeichern))
	m.HandleFunc("POST /verwaltung/erkennung/test", a.Auth.MitAdmin(a.VerwaltungTesten))
	m.HandleFunc("GET /tv", a.MitTVAnmeldung(a.TVSeite))
	m.HandleFunc("GET /tv/anmelden", a.TVAnmeldenSeite)
	m.HandleFunc("POST /tv/anmelden/start", a.TVAnmeldenStart)
	m.HandleFunc("GET /tv/anmelden/status", a.TVAnmeldenStatus)
	m.HandleFunc("GET /anmelden", a.Auth.Anmelden)
	m.HandleFunc("GET /auth/callback", a.Auth.Callback)
	m.HandleFunc("POST /abmelden", a.Auth.MitAnmeldung(a.AbMelden))
	m.HandleFunc("GET /healthz", a.Healthz)
	// embed.FS traegt die Pfade bereits mit "static/..." - FileServer trifft sie unter /static/.
	m.Handle("GET /static/", http.FileServer(http.FS(webDateien)))
	// Kurze Adresse fuer den Webflasher: /flasher -> /static/flasher/
	m.HandleFunc("GET /flasher", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/flasher/", http.StatusFound)
	})
	m.HandleFunc("GET /flasher/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		ziel := "/static/flasher/"
		if rest := r.PathValue("rest"); rest != "" {
			ziel += rest
		}
		http.Redirect(w, r, ziel, http.StatusFound)
	})
	// OTA fuer die Kamera: Versionsauskunft und Firmware-Abbild.
	m.HandleFunc("GET /firmware/latest", a.FirmwareNeueste)
	m.HandleFunc("GET /firmware/latest.json", a.FirmwareNeueste)
	m.HandleFunc("GET /firmware/vogelhaus.bin", a.FirmwareAbbild)
}

// FirmwareNeueste liefert die Auskunft fuer das OTA der Kamera (latest.json).
func (a *App) FirmwareNeueste(w http.ResponseWriter, r *http.Request) {
	daten, err := webDateien.ReadFile("static/flasher/firmware/latest.json")
	if err != nil {
		http.Error(w, "keine Firmware-Auskunft vorhanden", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(daten)
}

// FirmwareAbbild liefert das aktuelle Firmware-Abbild fuer das OTA der Kamera.
func (a *App) FirmwareAbbild(w http.ResponseWriter, r *http.Request) {
	daten, err := webDateien.ReadFile("static/flasher/firmware/vogelhaus.bin")
	if err != nil {
		http.Error(w, "kein Firmware-Abbild vorhanden", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(daten)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(daten)
}

func (a *App) Healthz(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.db.PingContext(r.Context()); err != nil {
		http.Error(w, "Datenbank nicht erreichbar", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

// --- Galerie --------------------------------------------------------------

type GalerieDaten struct {
	Titel      string
	Nutzer     *Nutzer
	CSRF       string
	Fotos      []Foto
	Gesamt     int
	Seite      int
	Seiten     int
	Filter     SuchFilter
	VonText    string
	BisText    string
	Haeuser    []string
	VorherURL  string
	NachherURL string
	Meldung    string
}

func (a *App) Galerie(w http.ResponseWriter, r *http.Request) {
	n := a.Auth.NutzerAusRequest(r)
	q := r.URL.Query()
	f := SuchFilter{
		Q:        strings.TrimSpace(q.Get("q")),
		Haus:     strings.TrimSpace(q.Get("haus")),
		Status:   strings.TrimSpace(q.Get("status")),
		ProSeite: 24,
	}
	vonText, bisText := q.Get("von"), q.Get("bis")
	if t, err := time.ParseInLocation("2006-01-02", vonText, time.Local); err == nil {
		f.Von = t
	} else {
		vonText = ""
	}
	if t, err := time.ParseInLocation("2006-01-02", bisText, time.Local); err == nil {
		f.Bis = t.AddDate(0, 0, 1)
	} else {
		bisText = ""
	}
	seite, _ := strconv.Atoi(q.Get("seite"))
	if seite < 1 {
		seite = 1
	}
	f.Seite = seite

	fotos, gesamt, err := a.Store.FotosSuchen(r.Context(), f)
	if err != nil {
		http.Error(w, "Suche fehlgeschlagen", http.StatusInternalServerError)
		log.Printf("Suche: %v", err)
		return
	}
	seiten := (gesamt + f.ProSeite - 1) / f.ProSeite
	haeuser, _ := a.Store.Haeuser(r.Context())

	daten := GalerieDaten{
		Titel: "Galerie", Nutzer: n, CSRF: n.CSRF, Fotos: fotos, Gesamt: gesamt,
		Seite: seite, Seiten: seiten, Filter: f, VonText: vonText, BisText: bisText,
		Haeuser: haeuser, Meldung: q.Get("meldung"),
	}
	if seite > 1 {
		daten.VorherURL = "/?" + suchQuery(f, vonText, bisText, seite-1)
	}
	if seite < seiten {
		daten.NachherURL = "/?" + suchQuery(f, vonText, bisText, seite+1)
	}
	a.rendern(w, "galerie", daten)
}

func suchQuery(f SuchFilter, von, bis string, seite int) string {
	v := url.Values{}
	if f.Q != "" {
		v.Set("q", f.Q)
	}
	if von != "" {
		v.Set("von", von)
	}
	if bis != "" {
		v.Set("bis", bis)
	}
	if f.Haus != "" {
		v.Set("haus", f.Haus)
	}
	if f.Status != "" {
		v.Set("status", f.Status)
	}
	if seite > 1 {
		v.Set("seite", strconv.Itoa(seite))
	}
	return v.Encode()
}

// --- Einzelfoto -----------------------------------------------------------

type FotoDaten struct {
	Titel   string
	Nutzer  *Nutzer
	CSRF    string
	Foto    *Foto
	Meldung string
	Fehler  string
}

func (a *App) FotoSeite(w http.ResponseWriter, r *http.Request) {
	n := a.Auth.NutzerAusRequest(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Ungültige Nummer", http.StatusBadRequest)
		return
	}
	foto, err := a.Store.FotoNachID(r.Context(), id)
	if err != nil {
		http.Error(w, "Datenbankfehler", http.StatusInternalServerError)
		return
	}
	if foto == nil {
		http.NotFound(w, r)
		return
	}
	a.rendern(w, "foto", FotoDaten{Titel: "Foto " + strconv.FormatInt(foto.ID, 10), Nutzer: n,
		CSRF: n.CSRF, Foto: foto, Meldung: r.URL.Query().Get("meldung")})
}

func (a *App) BildAusliefern(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Ungültige Nummer", http.StatusBadRequest)
		return
	}
	foto, err := a.Store.FotoNachID(r.Context(), id)
	if err != nil || foto == nil {
		http.NotFound(w, r)
		return
	}
	pfad := filepath.Join(a.K.BilderPfad(), foto.Datei)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeFile(w, r, pfad)
}

// --- Schreibende Aktionen -------------------------------------------------

func (a *App) FotoArtSpeichern(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	foto, _ := a.Store.FotoNachID(r.Context(), id)
	if foto == nil {
		http.NotFound(w, r)
		return
	}
	art := strings.TrimSpace(r.FormValue("art"))
	wiss := strings.TrimSpace(r.FormValue("wissenschaftlich"))
	notiz := strings.TrimSpace(r.FormValue("notiz"))
	if err := a.Store.FotoNotizSetzen(r.Context(), id, notiz); err != nil {
		http.Error(w, "Notiz speichern fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	meldung := "notiz-gespeichert"
	if art != "" || wiss != "" {
		if err := a.Store.FotoArtSetzen(r.Context(), id, art, wiss, 1.0, "manuell", "bestaetigt"); err != nil {
			http.Error(w, "Art speichern fehlgeschlagen", http.StatusInternalServerError)
			return
		}
		meldung = "art-gespeichert"
	}
	http.Redirect(w, r, "/foto/"+strconv.FormatInt(id, 10)+"?meldung="+meldung, http.StatusSeeOther)
}

func (a *App) FotoErkennen(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	foto, _ := a.Store.FotoNachID(r.Context(), id)
	if foto == nil {
		http.NotFound(w, r)
		return
	}
	if _, err := a.Erkennung.ErkennerFuer(); err != nil {
		http.Redirect(w, r, "/foto/"+strconv.FormatInt(id, 10)+"?meldung="+url.QueryEscape("Kein Erkennungsdienst eingerichtet: "+err.Error()), http.StatusSeeOther)
		return
	}
	_ = a.Store.FotoFehlerSetzen(r.Context(), id, "offen", "")
	a.Erkennung.Anstossen(id)
	http.Redirect(w, r, "/foto/"+strconv.FormatInt(id, 10)+"?meldung="+url.QueryEscape("Erkennung wurde angestoßen – Seite gleich neu laden."), http.StatusSeeOther)
}

func (a *App) FotoLoeschen(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	datei, err := a.Store.FotoLoeschen(r.Context(), id)
	if err != nil {
		http.Error(w, "Löschen fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	if datei != "" {
		_ = os.Remove(filepath.Join(a.K.BilderPfad(), datei))
	}
	http.Redirect(w, r, "/?meldung="+url.QueryEscape("Foto gelöscht"), http.StatusSeeOther)
}

func (a *App) AbMelden(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	a.Auth.Abmelden(w, r)
}

// --- Geraete-Upload -------------------------------------------------------

var hausMuster = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func hausSaeubern(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(s)
	s = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = s[:40]
	}
	if !hausMuster.MatchString(s) {
		s = "vogelhaus"
	}
	return s
}

const maxFotoGroesse = 10 << 20 // 10 MB

func (a *App) FotoHochladen(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.GeraeteTokenPruefen(r) {
		http.Error(w, "Geraeteschluessel fehlt oder ist falsch", http.StatusUnauthorized)
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "image/jpeg") {
		http.Error(w, "Nur image/jpeg wird angenommen", http.StatusUnsupportedMediaType)
		return
	}
	daten, err := io.ReadAll(io.LimitReader(r.Body, maxFotoGroesse+1))
	if err != nil {
		http.Error(w, "Foto konnte nicht gelesen werden", http.StatusBadRequest)
		return
	}
	if len(daten) == 0 || len(daten) > maxFotoGroesse {
		http.Error(w, "Foto fehlt oder ist zu gross (max. 10 MB)", http.StatusRequestEntityTooLarge)
		return
	}
	if len(daten) < 4 || daten[0] != 0xFF || daten[1] != 0xD8 {
		http.Error(w, "Das ist kein JPEG-Foto", http.StatusBadRequest)
		return
	}

	haus := hausSaeubern(r.URL.Query().Get("haus"))
	zufall := make([]byte, 3)
	_, _ = rand.Read(zufall)
	jetzt := time.Now()
	datei := jetzt.Format("2006-01-02_15-04-05") + "_" + haus + "_" + hex.EncodeToString(zufall) + ".jpg"

	zielpfad := filepath.Join(a.K.BilderPfad(), datei)
	tmp := zielpfad + ".tmp"
	if err := os.WriteFile(tmp, daten, 0o640); err != nil {
		log.Printf("Foto schreiben: %v", err)
		http.Error(w, "Foto konnte nicht gespeichert werden", http.StatusInternalServerError)
		return
	}
	if err := os.Rename(tmp, zielpfad); err != nil {
		_ = os.Remove(tmp)
		http.Error(w, "Foto konnte nicht gespeichert werden", http.StatusInternalServerError)
		return
	}

	foto, err := a.Store.FotoAnlegen(r.Context(), datei, haus, int64(len(daten)), jetzt)
	if err != nil {
		_ = os.Remove(zielpfad)
		log.Printf("Foto-Datensatz: %v", err)
		http.Error(w, "Foto konnte nicht gespeichert werden", http.StatusInternalServerError)
		return
	}
	if _, err := a.Erkennung.ErkennerFuer(); err == nil {
		a.Erkennung.Anstossen(foto.ID)
	}
	log.Printf("Foto empfangen: %s (%d Bytes, Haus %s, ID %d)", datei, len(daten), haus, foto.ID)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintf(w, "gespeichert als %s\n", datei)
}

// --- JSON-Schnittstelle ---------------------------------------------------

func (a *App) APIFotos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := SuchFilter{Q: q.Get("q"), Haus: q.Get("haus"), Status: q.Get("status"), Seite: 1, ProSeite: 100}
	if t, err := time.ParseInLocation("2006-01-02", q.Get("von"), time.Local); err == nil {
		f.Von = t
	}
	if t, err := time.ParseInLocation("2006-01-02", q.Get("bis"), time.Local); err == nil {
		f.Bis = t.AddDate(0, 0, 1)
	}
	if p, err := strconv.Atoi(q.Get("seite")); err == nil && p > 0 {
		f.Seite = p
	}
	if pp, err := strconv.Atoi(q.Get("pro_seite")); err == nil && pp > 0 && pp <= 200 {
		f.ProSeite = pp
	}
	fotos, gesamt, err := a.Store.FotosSuchen(r.Context(), f)
	if err != nil {
		http.Error(w, "Suche fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	type jsonFoto struct {
		ID               int64    `json:"id"`
		Datei            string   `json:"datei"`
		Haus             string   `json:"haus"`
		EmpfangenAm      string   `json:"empfangen_am"`
		Art              string   `json:"art"`
		Wissenschaftlich string   `json:"art_wissenschaftlich"`
		Konfidenz        float64  `json:"art_konfidenz"`
		Quelle           string   `json:"art_quelle"`
		Status           string   `json:"art_status"`
		Notiz            string   `json:"notiz"`
		Bild             string   `json:"bild"`
	}
	out := make([]jsonFoto, 0, len(fotos))
	for _, f := range fotos {
		out = append(out, jsonFoto{ID: f.ID, Datei: f.Datei, Haus: f.Haus, EmpfangenAm: f.EmpfangenAm.Format(time.RFC3339),
			Art: f.Art, Wissenschaftlich: f.ArtWiss, Konfidenz: f.ArtKonfidenz, Quelle: f.ArtQuelle, Status: f.ArtStatus,
			Notiz: f.Notiz, Bild: "/bild/" + strconv.FormatInt(f.ID, 10)})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"gesamt": gesamt, "seite": f.Seite, "fotos": out})
}

// --- Verwaltung (BYOK) ----------------------------------------------------

type VerwaltungDaten struct {
	Titel        string
	Nutzer       *Nutzer
	CSRF         string
	BYOK         BYOKEinstellungen
	OpenAIMask   string
	INatMask     string
	Meldung      string
	Fehler       string
	GeraetToken  bool
	HochladeURL  string
	Gesamt       int
	FehlerFotos  []Foto
	TestText     string
}

func (a *App) Verwaltung(w http.ResponseWriter, r *http.Request) {
	a.verwaltungRendern(w, r, "", r.URL.Query().Get("meldung"))
}

func (a *App) verwaltungRendern(w http.ResponseWriter, r *http.Request, testText, meldung string) {
	n := a.Auth.NutzerAusRequest(r)
	byok := a.Erkennung.Einstellungen()
	_, gesamt, _ := a.Store.FotosSuchen(r.Context(), SuchFilter{ProSeite: 1})
	fehler, _, _ := a.Store.FotosSuchen(r.Context(), SuchFilter{Status: "fehler", ProSeite: 5})
	d := VerwaltungDaten{
		Titel: "Verwaltung", Nutzer: n, CSRF: n.CSRF, BYOK: byok,
		OpenAIMask: Maskieren(byok.OpenAIKey), INatMask: Maskieren(byok.INatToken),
		Meldung: meldung, GeraetToken: a.K.DeviceToken != "", HochladeURL: a.K.BasisURL + "/foto?haus=gartenhaus",
		Gesamt: gesamt, FehlerFotos: fehler, TestText: testText,
	}
	a.rendern(w, "verwaltung", d)
}

func gueltigeBasisURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (a *App) VerwaltungSpeichern(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	anbieter := r.FormValue("anbieter")
	if anbieter != "openai" && anbieter != "inaturalist" {
		http.Error(w, "Unbekannter Anbieter", http.StatusBadRequest)
		return
	}
	if err := a.Store.EinstellungSetzen("erkennung.anbieter", anbieter); err != nil {
		http.Error(w, "Speichern fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	basis := strings.TrimSpace(r.FormValue("openai_basis_url"))
	if basis != "" {
		if !gueltigeBasisURL(basis) {
			http.Error(w, "OpenAI-Basis-URL muss mit http:// oder https:// beginnen", http.StatusBadRequest)
			return
		}
		_ = a.Store.EinstellungSetzen("erkennung.openai.basis_url", strings.TrimRight(basis, "/"))
	}
	modell := strings.TrimSpace(r.FormValue("openai_modell"))
	if modell != "" {
		_ = a.Store.EinstellungSetzen("erkennung.openai.modell", modell)
	}
	if r.FormValue("openai_key_loeschen") == "1" {
		_ = a.Store.EinstellungLoeschen("erkennung.openai.key")
	}
	if key := strings.TrimSpace(r.FormValue("openai_key")); key != "" {
		if len(key) < 8 {
			http.Error(w, "Der OpenAI-Schlüssel sieht zu kurz aus", http.StatusBadRequest)
			return
		}
		verschluesselt, err := Verschluesseln(a.Erkennung.Schluessel, key)
		if err != nil {
			http.Error(w, "Schlüssel konnte nicht gesichert werden", http.StatusInternalServerError)
			return
		}
		_ = a.Store.EinstellungSetzen("erkennung.openai.key", verschluesselt)
	}
	if r.FormValue("inat_token_loeschen") == "1" {
		_ = a.Store.EinstellungLoeschen("erkennung.inaturalist.token")
	}
	if tok := strings.TrimSpace(r.FormValue("inaturalist_token")); tok != "" {
		verschluesselt, err := Verschluesseln(a.Erkennung.Schluessel, tok)
		if err != nil {
			http.Error(w, "Token konnte nicht gesichert werden", http.StatusInternalServerError)
			return
		}
		_ = a.Store.EinstellungSetzen("erkennung.inaturalist.token", verschluesselt)
	}
	http.Redirect(w, r, "/verwaltung?meldung="+url.QueryEscape("Gespeichert."), http.StatusSeeOther)
}

func (a *App) VerwaltungTesten(w http.ResponseWriter, r *http.Request) {
	if !a.Auth.csrfPruefen(w, r) {
		return
	}
	bild := TestBild()
	if f, _, err := r.FormFile("testbild"); err == nil {
		defer f.Close()
		if daten, err := io.ReadAll(io.LimitReader(f, maxFotoGroesse)); err == nil && len(daten) > 0 {
			bild = daten
		}
	}
	erk, err := a.Erkennung.ErkennerFuer()
	if err != nil {
		a.verwaltungRendern(w, r, "Fehler: "+err.Error(), "")
		return
	}
	ctx, abbrechen := context.WithTimeout(r.Context(), 60*time.Second)
	defer abbrechen()
	v, err := erk.Erkenne(ctx, bild)
	if err != nil {
		a.verwaltungRendern(w, r, "Test mit "+erk.Name()+" fehlgeschlagen: "+err.Error(), "")
		return
	}
	if v.Art == "" && v.Wissenschaftlich == "" {
		a.verwaltungRendern(w, r, "Verbindung zu "+erk.Name()+" klappt, aber es wurde kein Vogel erkannt (bei einem Testbild ohne Vogel normal).", "")
		return
	}
	a.verwaltungRendern(w, r, fmt.Sprintf("Test mit %s: %s (%s), Sicherheit %s", erk.Name(), v.Art, v.Wissenschaftlich, bildFuncs["prozent"].(func(float64) string)(v.Konfidenz)), "")
}

func (a *App) rendern(w http.ResponseWriter, name string, daten any) {
	t, ok := a.Templates[name]
	if !ok {
		http.Error(w, "Vorlage fehlt", http.StatusInternalServerError)
		return
	}
	var buf strings.Builder
	if err := t.ExecuteTemplate(&buf, "layout", daten); err != nil {
		log.Printf("Vorlage %s: %v", name, err)
		http.Error(w, "Darstellungsfehler", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; form-action 'self'; frame-ancestors 'none'")
	_, _ = io.WriteString(w, buf.String())
}

var errNichtGefunden = errors.New("nicht gefunden")
