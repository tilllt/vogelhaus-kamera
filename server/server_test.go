package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
)

func testJPEG() []byte {
	return TestBild() // kleines gueltiges JPEG aus recognize.go
}

func testApp(t *testing.T, aendern func(*Konfig)) (*App, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	k := Konfig{
		BasisURL:       "http://example.test",
		Adresse:        ":0",
		DatenOrdner:    dir,
		SessionSecret:  "test-secret-mindestens-32-zeichen-lang",
		AuthDev:        true,
		OpenAIBasisURL: "http://127.0.0.1:1",
		OpenAIModell:   "test-modell",
		INatBasisURL:   "http://127.0.0.1:1",
	}
	if aendern != nil {
		aendern(&k)
	}
	_ = os.MkdirAll(k.BilderPfad(), 0o750)
	app, err := AppNeu(context.Background(), k)
	if err != nil {
		t.Fatalf("AppNeu: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	app.Erkennung.Starte(ctx)
	srv := httptest.NewServer(app.Mux)
	t.Cleanup(func() {
		cancel()
		srv.Close()
		_ = app.Store.Schliessen()
	})
	return app, srv
}

func postFoto(t *testing.T, basis, token, haus string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, basis+"/foto?haus="+url.QueryEscape(haus), strings.NewReader(string(testJPEG())))
	req.Header.Set("Content-Type", "image/jpeg")
	if token != "" {
		req.Header.Set("X-Geraet-Schluessel", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	return resp
}

func warteAufStatus(t *testing.T, app *App, id int64, status string) *Foto {
	t.Helper()
	ende := time.Now().Add(4 * time.Second)
	for time.Now().Before(ende) {
		f, err := app.Store.FotoNachID(context.Background(), id)
		if err == nil && f != nil && f.ArtStatus == status {
			return f
		}
		time.Sleep(20 * time.Millisecond)
	}
	f, _ := app.Store.FotoNachID(context.Background(), id)
	t.Fatalf("Status %q nicht erreicht, ist: %+v", status, f)
	return nil
}

func TestGeraeteTokenUndUpload(t *testing.T) {
	app, srv := testApp(t, func(k *Konfig) { k.DeviceToken = "geheim-123" })

	// falscher Schluessel
	resp := postFoto(t, srv.URL, "falsch", "gartenhaus")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("falscher Schluessel: erwartet 401, war %d", resp.StatusCode)
	}
	resp.Body.Close()

	// richtiger Schluessel
	resp = postFoto(t, srv.URL, "geheim-123", "Mein Häuschen!")
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("Upload: erwartet 201, war %d: %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	fotos, gesamt, err := app.Store.FotosSuchen(context.Background(), SuchFilter{ProSeite: 10})
	if err != nil || gesamt != 1 {
		t.Fatalf("erwartet 1 Foto, war %d (%v)", gesamt, err)
	}
	f := fotos[0]
	if f.Haus != "mein-haeuschen" {
		t.Errorf("Haus nicht gesaeubert: %q", f.Haus)
	}
	if _, err := os.Stat(filepath.Join(app.K.BilderPfad(), f.Datei)); err != nil {
		t.Errorf("Bilddatei fehlt: %v", err)
	}

	// kein JPEG
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/foto", strings.NewReader("kein bild"))
	req.Header.Set("Content-Type", "image/jpeg")
	req.Header.Set("X-Geraet-Schluessel", "geheim-123")
	resp2, _ := http.DefaultClient.Do(req)
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("Nicht-JPEG: erwartet 400, war %d", resp2.StatusCode)
	}
	resp2.Body.Close()
}

func TestGalerieSucheUndAPI(t *testing.T) {
	app, srv := testApp(t, nil)
	resp := postFoto(t, srv.URL, "", "gartenhaus")
	resp.Body.Close()
	fotos, _, _ := app.Store.FotosSuchen(context.Background(), SuchFilter{ProSeite: 10})
	id := fotos[0].ID
	_ = app.Store.FotoArtSetzen(context.Background(), id, "Amsel", "Turdus merula", 0.9, "test", "vorschlag")

	// Galerie mit Suche
	antwort, err := http.Get(srv.URL + "/?q=amsel")
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(antwort.Body)
	antwort.Body.Close()
	if antwort.StatusCode != 200 || !strings.Contains(string(html), "Amsel") {
		t.Fatalf("Suche nach Amsel findet nichts (HTTP %d)", antwort.StatusCode)
	}
	// Suche ohne Treffer
	antwort, _ = http.Get(srv.URL + "/?q=kolibri")
	html, _ = io.ReadAll(antwort.Body)
	antwort.Body.Close()
	if !strings.Contains(string(html), "Keine Fotos gefunden") {
		t.Errorf("Leere Suche zeigt keinen Hinweis")
	}
	// Haus-Filter
	antwort, _ = http.Get(srv.URL + "/?haus=anderes")
	html, _ = io.ReadAll(antwort.Body)
	antwort.Body.Close()
	if !strings.Contains(string(html), "Keine Fotos gefunden") {
		t.Errorf("Haus-Filter greift nicht")
	}

	// JSON-API
	antwort, _ = http.Get(srv.URL + "/api/fotos?q=amsel")
	var api struct {
		Gesamt int `json:"gesamt"`
		Fotos  []struct {
			Art string `json:"art"`
		} `json:"fotos"`
	}
	_ = json.NewDecoder(antwort.Body).Decode(&api)
	antwort.Body.Close()
	if api.Gesamt != 1 || len(api.Fotos) != 1 || api.Fotos[0].Art != "Amsel" {
		t.Fatalf("API-Suche falsch: %+v", api)
	}

	// Bildauslieferung
	antwort, _ = http.Get(srv.URL + "/bild/" + strconv.FormatInt(id, 10))
	if antwort.StatusCode != 200 || antwort.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("Bild: %d %s", antwort.StatusCode, antwort.Header.Get("Content-Type"))
	}
	antwort.Body.Close()
}

func formPost(t *testing.T, ziel string, werte url.Values) *http.Response {
	t.Helper()
	resp, err := http.PostForm(ziel, werte)
	if err != nil {
		t.Fatalf("POST %s: %v", ziel, err)
	}
	return resp
}

func TestBYOKSpeichernVerschluesselt(t *testing.T) {
	app, srv := testApp(t, nil)
	klartext := "sk-super-geheim-123456789"

	resp := formPost(t, srv.URL+"/verwaltung/erkennung", url.Values{
		"csrf":             {"dev-csrf"},
		"anbieter":         {"openai"},
		"openai_basis_url": {"https://api.example.com/v1/"},
		"openai_modell":    {"gpt-test"},
		"openai_key":       {klartext},
	})
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("Speichern: HTTP %d (Redirect erwartet/gefolgt)", resp.StatusCode)
	}

	// In der Datenbank steht der Schluessel nur verschluesselt.
	roh, ok, _ := app.Store.EinstellungHolen("erkennung.openai.key")
	if !ok || strings.Contains(roh, klartext) || !strings.HasPrefix(roh, "enc:") {
		t.Fatalf("Schluessel nicht verschluesselt gespeichert: %q", roh)
	}
	byok := app.Erkennung.Einstellungen()
	if byok.OpenAIKey != klartext || byok.OpenAIBasisURL != "https://api.example.com/v1" || byok.OpenAIModell != "gpt-test" {
		t.Fatalf("Einstellungen falsch: %+v", byok)
	}

	// Die Verwaltungsseite zeigt den Schluessel nicht im Klartext.
	antwort, _ := http.Get(srv.URL + "/verwaltung")
	html, _ := io.ReadAll(antwort.Body)
	antwort.Body.Close()
	if strings.Contains(string(html), klartext) {
		t.Errorf("Verwaltungsseite zeigt den Schluessel im Klartext")
	}
	if !strings.Contains(string(html), "…6789") {
		t.Errorf("Maskierung fehlt in der Verwaltungsseite")
	}

	// Falscher SESSION_SECRET kann nicht entschluesseln.
	if _, err := Entschluesseln([]byte("falscher-schluessel-012345678901234"), roh); err == nil {
		t.Errorf("Entschluesseln mit falschem Schluessel muss scheitern")
	}
}

func TestErkennungOpenAIKompatibel(t *testing.T) {
	var gesehenerKey, gesehenesModell string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		gesehenerKey = r.Header.Get("Authorization")
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gesehenesModell = req.Model
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"`+
			strings.ReplaceAll(`{"art":"Amsel","wissenschaftlich":"Turdus merula","sicherheit":0.87}`, `"`, `\"`)+
			`"}}]}`)
	}))
	defer fake.Close()

	app, srv := testApp(t, nil)
	_ = app.Store.EinstellungSetzen("erkennung.anbieter", "openai")
	_ = app.Store.EinstellungSetzen("erkennung.openai.basis_url", fake.URL+"/v1")
	_ = app.Store.EinstellungSetzen("erkennung.openai.modell", "bild-modell-1")
	verschl, _ := Verschluesseln(app.Erkennung.Schluessel, "sk-test-12345678")
	_ = app.Store.EinstellungSetzen("erkennung.openai.key", verschl)

	resp := postFoto(t, srv.URL, "", "gartenhaus")
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Upload: %d", resp.StatusCode)
	}
	fotos, _, _ := app.Store.FotosSuchen(context.Background(), SuchFilter{ProSeite: 5})
	f := warteAufStatus(t, app, fotos[0].ID, "vorschlag")

	if f.Art != "Amsel" || f.ArtWiss != "Turdus merula" || f.ArtKonfidenz < 0.8 || f.ArtQuelle != "openai" {
		t.Fatalf("Vorschlag falsch: %+v", f)
	}
	if gesehenerKey != "Bearer sk-test-12345678" || gesehenesModell != "bild-modell-1" {
		t.Errorf("Anfrage an Anbieter falsch: key=%q modell=%q", gesehenerKey, gesehenesModell)
	}
}

func TestErkennungFehlerWirdGespeichert(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"Schluessel ungueltig"}}`, http.StatusUnauthorized)
	}))
	defer fake.Close()

	app, srv := testApp(t, nil)
	_ = app.Store.EinstellungSetzen("erkennung.anbieter", "openai")
	_ = app.Store.EinstellungSetzen("erkennung.openai.basis_url", fake.URL+"/v1")
	verschl, _ := Verschluesseln(app.Erkennung.Schluessel, "sk-test-12345678")
	_ = app.Store.EinstellungSetzen("erkennung.openai.key", verschl)

	resp := postFoto(t, srv.URL, "", "gartenhaus")
	resp.Body.Close()
	fotos, _, _ := app.Store.FotosSuchen(context.Background(), SuchFilter{ProSeite: 5})
	f := warteAufStatus(t, app, fotos[0].ID, "fehler")
	if !strings.Contains(f.ArtFehler, "401") {
		t.Errorf("Fehlermeldung fehlt: %q", f.ArtFehler)
	}
}

func TestErkennungINaturalist(t *testing.T) {
	var token, feldname string
	var bildGroesse int
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/computervision/score_image" {
			http.NotFound(w, r)
			return
		}
		token = r.Header.Get("Authorization")
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		teil, err := mr.NextPart()
		if err == nil {
			feldname = teil.FormName()
			b, _ := io.ReadAll(teil)
			bildGroesse = len(b)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"results":[{"combined_score":0.93,"taxon":{"name":"Cyanistes caeruleus","preferred_common_name":"Blaumeise"}}]}`)
	}))
	defer fake.Close()

	app, srv := testApp(t, func(k *Konfig) { k.INatBasisURL = fake.URL })
	_ = app.Store.EinstellungSetzen("erkennung.anbieter", "inaturalist")
	verschl, _ := Verschluesseln(app.Erkennung.Schluessel, "jwt-test-token")
	_ = app.Store.EinstellungSetzen("erkennung.inaturalist.token", verschl)

	resp := postFoto(t, srv.URL, "", "gartenhaus")
	resp.Body.Close()
	fotos, _, _ := app.Store.FotosSuchen(context.Background(), SuchFilter{ProSeite: 5})
	f := warteAufStatus(t, app, fotos[0].ID, "vorschlag")

	if f.Art != "Blaumeise" || f.ArtWiss != "Cyanistes caeruleus" || f.ArtQuelle != "inaturalist" {
		t.Fatalf("iNaturalist-Vorschlag falsch: %+v", f)
	}
	if token != "Bearer jwt-test-token" || feldname != "image" || bildGroesse == 0 {
		t.Errorf("iNaturalist-Anfrage falsch: token=%q feld=%q groesse=%d", token, feldname, bildGroesse)
	}
}

// --- OIDC mit einem geliehenen Testanbieter -------------------------------

type oidcTestAnbieter struct {
	srv      *httptest.Server
	key      *rsa.PrivateKey
	kid      string
	clientID string
	secret   string
	nonce    string
	gruppen  []string
	email    string
	challenge string
}

func oidcAnbieterStarten(t *testing.T) *oidcTestAnbieter {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	o := &oidcTestAnbieter{key: key, kid: "test-key", clientID: "vogelhaus", secret: "client-geheim",
		email: "forscherin@example.org", gruppen: []string{"familie"}}
	mux := http.NewServeMux()
	o.srv = httptest.NewServer(mux)
	t.Cleanup(o.srv.Close)
	issuer := o.srv.URL + "/oidc"

	mux.HandleFunc("GET /oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                issuer,
			"authorization_endpoint":                issuer + "/authorize",
			"token_endpoint":                        issuer + "/token",
			"jwks_uri":                              issuer + "/jwks",
			"userinfo_endpoint":                     issuer + "/userinfo",
			"end_session_endpoint":                  issuer + "/logout",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": o.kid, "use": "sig", "alg": "RS256", "n": n, "e": e,
		}}})
	})
	mux.HandleFunc("POST /oidc/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		benutzer, pass, ok := r.BasicAuth()
		if !ok || benutzer != o.clientID || pass != o.secret {
			http.Error(w, "invalid_client", http.StatusUnauthorized)
			return
		}
		if r.FormValue("code") != "testcode" || r.FormValue("code_verifier") == "" {
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		// PKCE pruefen: S256(verifier) muss der challenge aus dem authorize-Aufruf entsprechen.
		if o.challenge != "" {
			summe := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(summe[:]) != o.challenge {
				http.Error(w, "invalid_grant (pkce)", http.StatusBadRequest)
				return
			}
		}
		jetzt := time.Now()
		ansprueche := map[string]any{
			"iss": issuer, "sub": "nutzer-1", "aud": o.clientID,
			"exp": jetzt.Add(time.Hour).Unix(), "iat": jetzt.Unix(), "nonce": o.nonce,
			"email": o.email, "name": "Test Forscherin", "groups": o.gruppen,
		}
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: o.key}, (&jose.SignerOptions{}).WithHeader("kid", o.kid))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		payload, _ := json.Marshal(ansprueche)
		obj, err := signer.Sign(payload)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		idToken, _ := obj.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at-" + o.challenge[:8], "token_type": "Bearer", "expires_in": 3600, "id_token": idToken,
		})
	})
	return o
}

// challenge wird im authorize-Schritt gemerkt (Test ruft /anmelden und liest die URL).
func (o *oidcTestAnbieter) setzeAusAuthURL(t *testing.T, authURL string) url.Values {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	o.nonce = q.Get("nonce")
	o.challenge = q.Get("code_challenge")
	return q
}

func TestOIDCAnmeldung(t *testing.T) {
	o := oidcAnbieterStarten(t)
	app, srv := testApp(t, func(k *Konfig) {
		k.AuthDev = false
		k.OIDCIssuer = o.srv.URL + "/oidc"
		k.OIDCClientID = o.clientID
		k.OIDCClientSecret = o.secret
		k.BasisURL = "http://example.test"
		k.ErlaubteGruppen = []string{"familie"}
	})
	app.Auth.OAuth.RedirectURL = "http://example.test/auth/callback"

	// 1. Ohne Sitzung: / leitet zur Anmeldung
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "/anmelden" {
		t.Fatalf("Ohne Sitzung: erwartet 302 /anmelden, war %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 2. /anmelden -> Anbieter mit state, nonce, PKCE
	resp, err = client.Get(srv.URL + "/anmelden")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 {
		t.Fatalf("/anmelden: HTTP %d", resp.StatusCode)
	}
	q := o.setzeAusAuthURL(t, resp.Header.Get("Location"))
	if q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("Anmelde-URL unvollstaendig: %v", q)
	}
	var anmeldeCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == cookieAnmeldung {
			anmeldeCookie = c
		}
	}
	if anmeldeCookie == nil {
		t.Fatal("Anmelde-Cookie fehlt")
	}

	// 3. Rueckweg vom Anbieter
	callbackURL := srv.URL + "/auth/callback?code=testcode&state=" + url.QueryEscape(q.Get("state"))
	req, _ := http.NewRequest(http.MethodGet, callbackURL, nil)
	req.AddCookie(anmeldeCookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 302 {
		t.Fatalf("Callback: HTTP %d: %s", resp.StatusCode, body)
	}
	var sitzungsCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == cookieSitzung {
			sitzungsCookie = c
		}
	}
	if sitzungsCookie == nil || sitzungsCookie.Value == "" {
		t.Fatal("Sitzungs-Cookie fehlt nach Callback")
	}
	if !strings.HasPrefix(sitzungsCookie.Value, "") || len(sitzungsCookie.Value) < 20 {
		t.Fatalf("Sitzungstoken zu kurz: %q", sitzungsCookie.Value)
	}

	// 4. Mit Sitzung: Galerie erreichbar
	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/", nil)
	req.AddCookie(sitzungsCookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Test Forscherin") {
		t.Fatalf("Galerie mit Sitzung: HTTP %d, Name sichtbar: %v", resp.StatusCode, strings.Contains(string(body), "Test Forscherin"))
	}

	// 5. CSRF: Formular ohne Token scheitert, mit Token klappt es
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/abmelden", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(sitzungsCookie)
	resp, _ = client.Do(req)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("Abmelden ohne CSRF: erwartet 403, war %d", resp.StatusCode)
	}

	// 6. Sitzung liegt in der DB und Abmelden loescht sie
	hash := tokenHash(sitzungsCookie.Value)
	sz, err := app.Store.SitzungHolen(context.Background(), hash)
	if err != nil || sz == nil || sz.Email != o.email {
		t.Fatalf("Sitzung in DB fehlt/falsch: %+v %v", sz, err)
	}
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/abmelden", strings.NewReader("csrf="+url.QueryEscape(sz.CSRF)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(sitzungsCookie)
	resp, _ = client.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 302 {
		t.Fatalf("Abmelden mit CSRF: erwartet 302, war %d", resp.StatusCode)
	}
	sz2, _ := app.Store.SitzungHolen(context.Background(), hash)
	if sz2 != nil {
		t.Errorf("Sitzung nach Abmelden noch da")
	}
}

func TestOIDCFalscheGruppe(t *testing.T) {
	o := oidcAnbieterStarten(t)
	o.gruppen = []string{"fremd"}
	app, srv := testApp(t, func(k *Konfig) {
		k.AuthDev = false
		k.OIDCIssuer = o.srv.URL + "/oidc"
		k.OIDCClientID = o.clientID
		k.OIDCClientSecret = o.secret
		k.ErlaubteGruppen = []string{"familie"}
	})
	app.Auth.OAuth.RedirectURL = "http://example.test/auth/callback"

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, _ := client.Get(srv.URL + "/anmelden")
	resp.Body.Close()
	q := o.setzeAusAuthURL(t, resp.Header.Get("Location"))
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == cookieAnmeldung {
			cookie = c
		}
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/auth/callback?code=testcode&state="+url.QueryEscape(q.Get("state")), nil)
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "Kein Zugang") {
		t.Fatalf("falsche Gruppe: erwartet 403, war %d: %s", resp.StatusCode, body)
	}
}

var _ = oidc.ClientContext
var _ sync.Mutex
