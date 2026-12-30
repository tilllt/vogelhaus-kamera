package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Nutzer ist die angemeldete Person (aus OIDC oder lokaler Entwicklung).
type Nutzer struct {
	Sub         string
	Email       string
	Name        string
	Gruppen     []string
	Admin       bool
	CSRF        string
	SitzungHash string
	IDToken     string
}

type Auth struct {
	K         Konfig
	Store     *Store
	Dev       bool
	Provider  *oidc.Provider
	Verifier  *oidc.IDTokenVerifier
	OAuth     *oauth2.Config
	EndeURL   string
	Templates *template.Template

	// Geräte-Anmeldung (RFC 8628) für Fernseher ohne Tastatur.
	GeraeteEndpunkt string
	geraeteMu       sync.Mutex
	geraete         map[string]*geraeteAuftrag
}

const (
	cookieSitzung  = "vh_sitzung"
	cookieAnmeldung = "vh_anmeldung"
)

func AuthEinrichten(ctx context.Context, k Konfig, store *Store) (*Auth, error) {
	a := &Auth{K: k, Store: store, Dev: k.AuthDev, geraete: map[string]*geraeteAuftrag{}}
	if k.AuthDev {
		log.Println("WARNUNG: AUTH_DEV=1 – Anmeldung ist ausgeschaltet (nur fuer lokale Tests)")
		return a, nil
	}
	if len(k.OIDCScopes) == 0 {
		k.OIDCScopes = []string{"openid", "profile", "email"}
		a.K.OIDCScopes = k.OIDCScopes
	}
	provider, err := oidc.NewProvider(ctx, k.OIDCIssuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC-Anbieter %s nicht erreichbar: %w", k.OIDCIssuer, err)
	}
	a.Provider = provider
	a.Verifier = provider.Verifier(&oidc.Config{ClientID: k.OIDCClientID})
	a.OAuth = &oauth2.Config{
		ClientID:     k.OIDCClientID,
		ClientSecret: k.OIDCClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  k.BasisURL + "/auth/callback",
		Scopes:       k.OIDCScopes,
	}
	var disc struct {
		EndSessionEndpoint          string `json:"end_session_endpoint"`
		DeviceAuthorizationEndpoint string `json:"device_authorization_endpoint"`
	}
	_ = provider.Claims(&disc)
	a.EndeURL = disc.EndSessionEndpoint
	a.GeraeteEndpunkt = disc.DeviceAuthorizationEndpoint
	return a, nil
}

// --- signierte Cookie-Nutzlast fuer den Anmeldevorgang --------------------

type anmeldeZustand struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Bis      int64  `json:"b"`
}

func (a *Auth) signieren(nutzlast []byte) string {
	mac := hmac.New(sha256.New, []byte(a.K.SessionSecret))
	mac.Write(nutzlast)
	return base64.RawURLEncoding.EncodeToString(nutzlast) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *Auth) pruefen(wert string) ([]byte, bool) {
	teile := strings.Split(wert, ".")
	if len(teile) != 2 {
		return nil, false
	}
	nutzlast, err := base64.RawURLEncoding.DecodeString(teile[0])
	if err != nil {
		return nil, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(teile[1])
	if err != nil {
		return nil, false
	}
	mac := hmac.New(sha256.New, []byte(a.K.SessionSecret))
	mac.Write(nutzlast)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, false
	}
	return nutzlast, true
}

func zufallBase64(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (a *Auth) cookieSetzen(w http.ResponseWriter, name, wert string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    wert,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   strings.HasPrefix(a.K.BasisURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
}

// --- Anmeldung ------------------------------------------------------------

func (a *Auth) Anmelden(w http.ResponseWriter, r *http.Request) {
	if a.Dev {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if r.URL.Query().Get("abmelden") == "1" {
		a.cookieSetzen(w, cookieSitzung, "", -1)
	}
	state := zufallBase64(24)
	nonce := zufallBase64(24)
	verifier := zufallBase64(48)
	summe := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(summe[:])

	zustand, _ := json.Marshal(anmeldeZustand{State: state, Nonce: nonce, Verifier: verifier, Bis: time.Now().Add(10 * time.Minute).Unix()})
	a.cookieSetzen(w, cookieAnmeldung, a.signieren(zustand), 600)

	ziel := a.OAuth.AuthCodeURL(state,
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	)
	http.Redirect(w, r, ziel, http.StatusFound)
}

type idTokenAnsprueche struct {
	Email             string   `json:"email"`
	Name              string   `json:"name"`
	PreferredUsername string   `json:"preferred_username"`
	Groups            []string `json:"groups"`
}

func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
	if a.Dev {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	q := r.URL.Query()
	if fehler := q.Get("error"); fehler != "" {
		http.Error(w, "Anmeldung abgebrochen: "+q.Get("error_description"), http.StatusBadRequest)
		return
	}
	code, state := q.Get("code"), q.Get("state")
	if code == "" || state == "" {
		http.Error(w, "Anmeldung unvollstaendig (code/state fehlt)", http.StatusBadRequest)
		return
	}
	c, err := r.Cookie(cookieAnmeldung)
	if err != nil {
		http.Error(w, "Anmelde-Cookie fehlt – bitte neu anmelden.", http.StatusBadRequest)
		return
	}
	roh, ok := a.pruefen(c.Value)
	if !ok {
		http.Error(w, "Anmelde-Cookie ungueltig – bitte neu anmelden.", http.StatusBadRequest)
		return
	}
	var z anmeldeZustand
	if err := json.Unmarshal(roh, &z); err != nil || time.Now().Unix() > z.Bis {
		http.Error(w, "Anmeldung abgelaufen – bitte neu anmelden.", http.StatusBadRequest)
		return
	}
	if subtle.ConstantTimeCompare([]byte(state), []byte(z.State)) != 1 {
		http.Error(w, "Anmeldung passt nicht (state) – bitte neu anmelden.", http.StatusBadRequest)
		return
	}

	ctx, abbrechen := context.WithTimeout(r.Context(), 20*time.Second)
	defer abbrechen()
	tok, err := a.OAuth.Exchange(ctx, code, oauth2.VerifierOption(z.Verifier))
	if err != nil {
		log.Printf("OIDC-Token-Tausch fehlgeschlagen: %v", err)
		http.Error(w, "Anmeldung fehlgeschlagen (Token-Tausch). Bitte erneut versuchen.", http.StatusBadGateway)
		return
	}
	rohID, _ := tok.Extra("id_token").(string)
	if rohID == "" {
		http.Error(w, "Anmeldung fehlgeschlagen (kein ID-Token erhalten)", http.StatusBadGateway)
		return
	}
	idTok, err := a.Verifier.Verify(ctx, rohID)
	if err != nil {
		log.Printf("ID-Token ungueltig: %v", err)
		http.Error(w, "Anmeldung fehlgeschlagen (ID-Token ungueltig)", http.StatusUnauthorized)
		return
	}
	if idTok.Nonce != z.Nonce {
		http.Error(w, "Anmeldung fehlgeschlagen (nonce)", http.StatusUnauthorized)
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
	if !a.darfRein(ans.Groups) {
		http.Error(w, "Kein Zugang: Dein Konto ist nicht in einer erlaubten Gruppe.", http.StatusForbidden)
		return
	}

	// Neue Sitzung anlegen, alte Sitzung (falls vorhanden) verwerfen.
	if err := a.sitzungAnlegen(w, r, idTok.Subject, ans.Email, name, ans.Groups, rohID); err != nil {
		log.Printf("Sitzung speichern: %v", err)
		http.Error(w, "Sitzung konnte nicht gespeichert werden", http.StatusInternalServerError)
		return
	}
	a.cookieSetzen(w, cookieAnmeldung, "", -1)
	http.Redirect(w, r, "/", http.StatusFound)
}

// sitzungAnlegen erzeugt eine Sitzung in der Datenbank und setzt das Cookie.
func (a *Auth) sitzungAnlegen(w http.ResponseWriter, r *http.Request, sub, email, name string, gruppen []string, idToken string) error {
	a.abmeldenLokal(r)
	token := zufallBase64(32)
	csrf := zufallBase64(24)
	err := a.Store.SitzungAnlegen(r.Context(), Sitzung{
		TokenHash: tokenHash(token), Sub: sub, Email: email, Name: name,
		Gruppen: gruppen, CSRF: csrf, Ablauf: time.Now().Add(SitzungsDauer),
		IDToken: idToken,
	})
	if err != nil {
		return err
	}
	a.cookieSetzen(w, cookieSitzung, token, int(SitzungsDauer.Seconds()))
	return nil
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (a *Auth) darfRein(gruppen []string) bool {
	if len(a.K.ErlaubteGruppen) == 0 {
		return true
	}
	for _, soll := range a.K.ErlaubteGruppen {
		for _, hat := range gruppen {
			if strings.EqualFold(soll, hat) {
				return true
			}
		}
	}
	return false
}

func (a *Auth) istAdmin(email string, gruppen []string) bool {
	if len(a.K.AdminGruppen) == 0 && len(a.K.AdminEmails) == 0 {
		return true // kleine Installation: alle angemeldeten Personen duerfen verwalten
	}
	for _, soll := range a.K.AdminEmails {
		if strings.EqualFold(soll, email) {
			return true
		}
	}
	for _, soll := range a.K.AdminGruppen {
		for _, hat := range gruppen {
			if strings.EqualFold(soll, hat) {
				return true
			}
		}
	}
	return false
}

// NutzerAusRequest liefert die angemeldete Person oder nil.
func (a *Auth) NutzerAusRequest(r *http.Request) *Nutzer {
	if a.Dev {
		return &Nutzer{Sub: "dev", Email: "dev@localhost", Name: "Entwicklungsmodus",
			Gruppen: []string{"dev"}, Admin: true, CSRF: "dev-csrf"}
	}
	c, err := r.Cookie(cookieSitzung)
	if err != nil || c.Value == "" {
		return nil
	}
	hash := tokenHash(c.Value)
	sz, err := a.Store.SitzungHolen(r.Context(), hash)
	if err != nil || sz == nil {
		return nil
	}
	return &Nutzer{Sub: sz.Sub, Email: sz.Email, Name: sz.Name, Gruppen: sz.Gruppen,
		Admin: a.istAdmin(sz.Email, sz.Gruppen), CSRF: sz.CSRF, SitzungHash: hash, IDToken: sz.IDToken}
}

func (a *Auth) abmeldenLokal(r *http.Request) {
	if a.Dev {
		return
	}
	if c, err := r.Cookie(cookieSitzung); err == nil && c.Value != "" {
		_ = a.Store.SitzungLoeschen(r.Context(), tokenHash(c.Value))
	}
}

// Abmelden beendet die Sitzung hier und (falls der Anbieter es kann) auch beim Anmeldedienst.
func (a *Auth) Abmelden(w http.ResponseWriter, r *http.Request) {
	if a.Dev {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	n := a.NutzerAusRequest(r)
	if n != nil && a.istAdmin(n.Email, n.Gruppen) == false {
		// nichts Besonderes
	}
	a.abmeldenLokal(r)
	a.cookieSetzen(w, cookieSitzung, "", -1)
	if a.EndeURL != "" && n != nil {
		ziel, err := url.Parse(a.EndeURL)
		if err == nil {
			q := ziel.Query()
			if n.IDToken != "" {
				q.Set("id_token_hint", n.IDToken)
			}
			q.Set("post_logout_redirect_uri", a.K.BasisURL+"/")
			ziel.RawQuery = q.Encode()
			http.Redirect(w, r, ziel.String(), http.StatusFound)
			return
		}
	}
	http.Redirect(w, r, "/anmelden", http.StatusFound)
}

// --- Middleware -----------------------------------------------------------

func (a *Auth) MitAnmeldung(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.NutzerAusRequest(r) == nil {
			http.Redirect(w, r, "/anmelden", http.StatusFound)
			return
		}
		next(w, r)
	}
}

func (a *Auth) MitAdmin(next http.HandlerFunc) http.HandlerFunc {
	return a.MitAnmeldung(func(w http.ResponseWriter, r *http.Request) {
		if n := a.NutzerAusRequest(r); n == nil || !n.Admin {
			http.Error(w, "Kein Zugang zur Verwaltung.", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

// csrfPruefen gilt fuer alle Formulare angemeldeter Personen.
func (a *Auth) csrfPruefen(w http.ResponseWriter, r *http.Request) bool {
	n := a.NutzerAusRequest(r)
	if n == nil {
		http.Error(w, "Nicht angemeldet", http.StatusUnauthorized)
		return false
	}
	if erlaubt := r.Header.Get("Sec-Fetch-Site"); erlaubt != "" && erlaubt != "same-origin" && erlaubt != "none" {
		http.Error(w, "Unerlaubte Herkunft", http.StatusForbidden)
		return false
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formular unlesbar", http.StatusBadRequest)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(r.FormValue("csrf")), []byte(n.CSRF)) != 1 {
		http.Error(w, "Ungueltiges Formular-Token (CSRF). Seite neu laden.", http.StatusForbidden)
		return false
	}
	return true
}

// GeraeteTokenPruefen prueft den Schluessel der Kamera am Upload.
func (a *Auth) GeraeteTokenPruefen(r *http.Request) bool {
	if a.K.DeviceToken == "" {
		return true // offene Installation (fuer den Einstieg zu Hause)
	}
	token := r.Header.Get("X-Geraet-Schluessel")
	if token == "" {
		token = r.URL.Query().Get("schluessel")
	}
	if token == "" {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimPrefix(h, "Bearer ")
		}
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(a.K.DeviceToken)) == 1
}
