package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// --- TV-Seite -------------------------------------------------------------

type TVDaten struct {
	Titel    string
	Nutzer   *Nutzer
	Haeuser  []string
	Haus     string
	Status   string
	CSRF     string
}

// MitTVAnmeldung schickt nicht angemeldete Fernseher auf die Code-Anmeldung.
func (a *App) MitTVAnmeldung(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.Auth.NutzerAusRequest(r) == nil {
			http.Redirect(w, r, "/tv/anmelden", http.StatusFound)
			return
		}
		next(w, r)
	}
}

func (a *App) TVSeite(w http.ResponseWriter, r *http.Request) {
	n := a.Auth.NutzerAusRequest(r)
	haeuser, _ := a.Store.Haeuser(r.Context())
	haus := r.URL.Query().Get("haus")
	status := r.URL.Query().Get("status")
	if status != "vorschlag" && status != "bestaetigt" {
		status = ""
	}
	// Ein unbekanntes Haus ignorieren, damit die Leiste ehrlich bleibt.
	if haus != "" {
		bekannt := false
		for _, h := range haeuser {
			if h == haus {
				bekannt = true
			}
		}
		if !bekannt {
			haus = ""
		}
	}
	a.rendern(w, "tv", TVDaten{Titel: "Vogelhaus TV", Nutzer: n, Haeuser: haeuser, Haus: haus, Status: status, CSRF: n.CSRF})
}

// --- Code-Anmeldung für Fernseher (OAuth 2.0 Device Authorization Grant) --

type geraeteAuftrag struct {
	DeviceCode       string
	UserCode         string
	VerificationURI  string
	VerificationURI2 string // mit vorbelegtem Code
	Interval         time.Duration
	NaechsteAbfrage  time.Time
	Ablauf           time.Time
	// Ergebnis für die wartende Seite
	Ergebnis string // "" = wartet, "ok", "abgelehnt", "abgelaufen", "fehler"
	Meldung  string
}

type TVAnmeldeDaten struct {
	Titel   string
	Nutzer  *Nutzer
	Fehler  string
	Auftrag *geraeteAuftrag
	Kette   string // signierte Kennung des Auftrags (fuer die Statusabfrage)
}

const tvd = 15 * time.Minute

func (a *App) TVAnmeldenSeite(w http.ResponseWriter, r *http.Request) {
	if a.Auth.Dev || a.Auth.NutzerAusRequest(r) != nil {
		http.Redirect(w, r, "/tv", http.StatusFound)
		return
	}
	a.rendern(w, "tv_anmelden", TVAnmeldeDaten{Titel: "Anmelden am Fernseher", Fehler: r.URL.Query().Get("fehler")})
}

func (a *App) TVAnmeldenStart(w http.ResponseWriter, r *http.Request) {
	if a.Auth.Dev || a.Auth.NutzerAusRequest(r) != nil {
		http.Redirect(w, r, "/tv", http.StatusFound)
		return
	}
	if a.Auth.GeraeteEndpunkt == "" {
		a.rendern(w, "tv_anmelden", TVAnmeldeDaten{Titel: "Anmelden am Fernseher",
			Fehler: "Der Anmeldedienst bietet keine Code-Anmeldung an (device_authorization_endpoint fehlt)."})
		return
	}
	auftrag, err := a.geraeteAuftragStarten(r.Context())
	if err != nil {
		log.Printf("Geraete-Anmeldung starten: %v", err)
		a.rendern(w, "tv_anmelden", TVAnmeldeDaten{Titel: "Anmelden am Fernseher",
			Fehler: "Code-Anmeldung konnte nicht gestartet werden: " + err.Error()})
		return
	}

	kennung := zufallBase64(24)
	a.Auth.geraeteMu.Lock()
	// Aufraeumen alter Auftraege
	for k, v := range a.Auth.geraete {
		if time.Now().After(v.Ablauf.Add(5 * time.Minute)) {
			delete(a.Auth.geraete, k)
		}
	}
	a.Auth.geraete[kennung] = auftrag
	a.Auth.geraeteMu.Unlock()

	kette := a.Auth.signieren([]byte(kennung))
	a.Auth.cookieSetzen(w, "vh_geraet", kette, 900)
	kopie := *auftrag
	a.rendern(w, "tv_anmelden", TVAnmeldeDaten{Titel: "Anmelden am Fernseher", Auftrag: &kopie, Kette: kennung})
}

func (a *App) geraeteAuftragStarten(ctx context.Context) (*geraeteAuftrag, error) {
	form := url.Values{
		"client_id": {a.K.OIDCClientID},
		"scope":     {strings.Join(a.K.OIDCScopes, " ")},
	}
	ctx2, abbrechen := context.WithTimeout(ctx, 15*time.Second)
	defer abbrechen()
	req, err := http.NewRequestWithContext(ctx2, http.MethodPost, a.Auth.GeraeteEndpunkt, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(a.K.OIDCClientID, a.K.OIDCClientSecret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	roh, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	var antwort struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int    `json:"expires_in"`
		Interval                int    `json:"interval"`
		Error                   string `json:"error"`
		ErrorDescription        string `json:"error_description"`
	}
	_ = json.Unmarshal(roh, &antwort)
	if resp.StatusCode != http.StatusOK || antwort.Error != "" || antwort.DeviceCode == "" {
		beschreibung := antwort.ErrorDescription
		if beschreibung == "" {
			beschreibung = kuerzen(string(roh), 200)
		}
		if antwort.Error == "unauthorized_client" {
			beschreibung = "Der Anmelde-Client darf den Geräte-Code nicht benutzen (in PicoIDP beim Client die Grant-Art urn:ietf:params:oauth:grant-type:device_code erlauben)."
		}
		return nil, fmt.Errorf("HTTP %d %s: %s", resp.StatusCode, antwort.Error, beschreibung)
	}
	if antwort.Interval <= 0 {
		antwort.Interval = 5
	}
	if antwort.ExpiresIn <= 0 {
		antwort.ExpiresIn = 600
	}
	if antwort.VerificationURIComplete == "" {
		antwort.VerificationURIComplete = antwort.VerificationURI
	}
	return &geraeteAuftrag{
		DeviceCode:       antwort.DeviceCode,
		UserCode:         antwort.UserCode,
		VerificationURI:  antwort.VerificationURI,
		VerificationURI2: antwort.VerificationURIComplete,
		Interval:         time.Duration(antwort.Interval) * time.Second,
		Ablauf:           time.Now().Add(time.Duration(antwort.ExpiresIn) * time.Second),
	}, nil
}

// TVAnmeldenStatus wird alle paar Sekunden von der Warte-Seite aufgerufen.
// Er antwortet als JSON und setzt bei Erfolg das Sitzungs-Cookie.
func (a *App) TVAnmeldenStatus(w http.ResponseWriter, r *http.Request) {
	antwort := map[string]any{"status": "wartet"}
	sende := func() {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(antwort)
	}
	if a.Auth.Dev {
		antwort["status"] = "ok"
		sende()
		return
	}
	kennung := r.URL.Query().Get("k")
	c, err := r.Cookie("vh_geraet")
	if err != nil || c.Value == "" {
		antwort["status"] = "fehler"
		antwort["meldung"] = "Anmeldevorgang nicht gefunden. Bitte neu starten."
		sende()
		return
	}
	roh, ok := a.Auth.pruefen(c.Value)
	if !ok || string(roh) != kennung || kennung == "" {
		antwort["status"] = "fehler"
		antwort["meldung"] = "Anmeldevorgang passt nicht zu diesem Gerät. Bitte neu starten."
		sende()
		return
	}

	a.Auth.geraeteMu.Lock()
	auftrag, vorhanden := a.Auth.geraete[kennung]
	if !vorhanden {
		a.Auth.geraeteMu.Unlock()
		antwort["status"] = "fehler"
		antwort["meldung"] = "Anmeldevorgang abgelaufen. Bitte neu starten."
		sende()
		return
	}
	if auftrag.Ergebnis != "" {
		ergebnis, meldung := auftrag.Ergebnis, auftrag.Meldung
		delete(a.Auth.geraete, kennung)
		a.Auth.geraeteMu.Unlock()
		antwort["status"] = ergebnis
		if meldung != "" {
			antwort["meldung"] = meldung
		}
		sende()
		return
	}
	if time.Now().After(auftrag.Ablauf) {
		delete(a.Auth.geraete, kennung)
		a.Auth.geraeteMu.Unlock()
		antwort["status"] = "abgelaufen"
		sende()
		return
	}
	if time.Now().Before(auftrag.NaechsteAbfrage) {
		a.Auth.geraeteMu.Unlock()
		sende()
		return
	}
	auftrag.NaechsteAbfrage = time.Now().Add(auftrag.Interval)
	deviceCode := auftrag.DeviceCode
	a.Auth.geraeteMu.Unlock()

	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {deviceCode},
	}
	ctx, abbrechen := context.WithTimeout(r.Context(), 15*time.Second)
	defer abbrechen()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Auth.OAuth.Endpoint.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		antwort["status"] = "fehler"
		antwort["meldung"] = "Anfrage an den Anmeldedienst fehlgeschlagen."
		sende()
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(a.K.OIDCClientID, a.K.OIDCClientSecret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		antwort["status"] = "wartet"
		antwort["meldung"] = "Anmeldedienst gerade nicht erreichbar – weiter warten."
		sende()
		return
	}
	defer resp.Body.Close()
	rohTok, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))

	var tok struct {
		IDToken          string `json:"id_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(rohTok, &tok)

	if resp.StatusCode != http.StatusOK || tok.IDToken == "" {
		ergebnis := "wartet"
		meldung := ""
		switch tok.Error {
		case "authorization_pending":
			// weiter warten
		case "slow_down":
			a.verlaengereIntervall(kennung)
		case "access_denied":
			ergebnis = "abgelehnt"
		case "expired_token":
			ergebnis = "abgelaufen"
		case "":
			ergebnis = "fehler"
			meldung = fmt.Sprintf("Anmeldedienst antwortet HTTP %d", resp.StatusCode)
		default:
			ergebnis = "fehler"
			meldung = tok.Error + ": " + tok.ErrorDescription
		}
		if ergebnis != "wartet" {
			a.setzeErgebnis(kennung, ergebnis, meldung)
		}
		antwort["status"] = ergebnis
		if meldung != "" {
			antwort["meldung"] = meldung
		}
		sende()
		return
	}

	ctxV, abbrechenV := context.WithTimeout(r.Context(), 10*time.Second)
	defer abbrechenV()
	idTok, err := a.Auth.Verifier.Verify(ctxV, tok.IDToken)
	if err != nil {
		a.setzeErgebnis(kennung, "fehler", "ID-Token ungueltig")
		antwort["status"] = "fehler"
		antwort["meldung"] = "ID-Token ungueltig: " + err.Error()
		sende()
		return
	}
	var ans idTokenAnsprueche
	_ = idTok.Claims(&ans)
	name := ans.Name
	if name == "" {
		name = ans.PreferredUsername
	}
	if name == "" {
		name = ans.Email
	}
	if !a.Auth.darfRein(ans.Groups) {
		a.setzeErgebnis(kennung, "fehler", "Kein Zugang: Konto ist nicht in einer erlaubten Gruppe.")
		antwort["status"] = "fehler"
		antwort["meldung"] = "Kein Zugang: Dein Konto ist nicht in einer erlaubten Gruppe."
		sende()
		return
	}
	if err := a.Auth.sitzungAnlegen(w, r, idTok.Subject, ans.Email, name, ans.Groups, tok.IDToken); err != nil {
		log.Printf("TV-Sitzung speichern: %v", err)
		antwort["status"] = "fehler"
		antwort["meldung"] = "Sitzung konnte nicht gespeichert werden."
		sende()
		return
	}
	a.Auth.geraeteMu.Lock()
	delete(a.Auth.geraete, kennung)
	a.Auth.geraeteMu.Unlock()
	antwort["status"] = "ok"
	antwort["weiter"] = "/tv"
	sende()
}

func (a *App) verlaengereIntervall(kennung string) {
	a.Auth.geraeteMu.Lock()
	defer a.Auth.geraeteMu.Unlock()
	if v, ok := a.Auth.geraete[kennung]; ok {
		v.Interval += 5 * time.Second
		v.NaechsteAbfrage = time.Now().Add(v.Interval)
	}
}

func (a *App) setzeErgebnis(kennung, ergebnis, meldung string) {
	a.Auth.geraeteMu.Lock()
	defer a.Auth.geraeteMu.Unlock()
	if v, ok := a.Auth.geraete[kennung]; ok {
		v.Ergebnis = ergebnis
		v.Meldung = meldung
	}
}
