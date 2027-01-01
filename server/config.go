package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Konfiguration kommt vollständig aus Umgebungsvariablen. Siehe deploy/.env.example.
type Konfig struct {
	BasisURL      string // öffentliche Adresse der App, z. B. https://vogelhaus.example.com
	Adresse       string // Lauschadresse, z. B. :8090
	DatenOrdner   string
	SessionSecret string

	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCScopes       []string
	ErlaubteGruppen  []string
	AdminGruppen     []string
	AdminEmails      []string

	// Nur für lokale Entwicklung/Tests: Anmeldung überspringen.
	AuthDev bool

	DeviceToken string

	// BYOK-Ausgangswerte aus der Umgebung (können in der Verwaltung überschrieben werden).
	OpenAIKey      string
	OpenAIBasisURL string
	OpenAIModell   string
	INatToken      string
	INatBasisURL   string
}

func umgebung(name, standard string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return standard
}

func liste(name string) []string {
	var out []string
	for _, t := range strings.Split(os.Getenv(name), ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func KonfigLaden() (Konfig, error) {
	// Viele Hoster (Render, Railway, Koyeb ...) geben PORT und ihre oeffentliche
	// Adresse vor; beides wird benutzt, wenn BASE_URL/ADRESSE nicht gesetzt sind.
	adresse := strings.TrimSpace(os.Getenv("ADRESSE"))
	if adresse == "" {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			adresse = ":" + strings.TrimPrefix(port, ":")
		} else {
			adresse = ":8090"
		}
	}
	basis := strings.TrimSpace(os.Getenv("BASE_URL"))
	if basis == "" {
		for _, name := range []string{"RENDER_EXTERNAL_URL", "RAILWAY_PUBLIC_DOMAIN", "KOYEB_PUBLIC_DOMAIN", "NORTHFLANK_PUBLIC_URL"} {
			v := strings.TrimSpace(os.Getenv(name))
			if v == "" {
				continue
			}
			if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
				v = "https://" + v
			}
			basis = v
			break
		}
	}
	if basis == "" {
		basis = "http://localhost:8090"
	}
	k := Konfig{
		BasisURL:         strings.TrimRight(basis, "/"),
		Adresse:          adresse,
		DatenOrdner:      umgebung("DATEN_ORDNER", "./data"),
		SessionSecret:    os.Getenv("SESSION_SECRET"),
		OIDCIssuer:       strings.TrimSpace(os.Getenv("OIDC_ISSUER")), // Schraegstrich am Ende behalten: Authentik-Issuer endet auf "/"
		OIDCClientID:     os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCScopes:       liste("OIDC_SCOPES"),
		ErlaubteGruppen:  liste("ERLAUBTE_GRUPPEN"),
		AdminGruppen:     liste("ADMIN_GRUPPEN"),
		AdminEmails:      liste("ADMIN_EMAILS"),
		AuthDev:          os.Getenv("AUTH_DEV") == "1",
		DeviceToken:      os.Getenv("DEVICE_TOKEN"),
		OpenAIKey:        os.Getenv("OPENAI_API_KEY"),
		OpenAIBasisURL:   umgebung("OPENAI_BASIS_URL", "https://api.openai.com/v1"),
		OpenAIModell:     umgebung("OPENAI_MODELL", "gpt-4o-mini"),
		INatToken:        os.Getenv("INATURALIST_TOKEN"),
		INatBasisURL:     umgebung("INATURALIST_BASIS_URL", "https://api.inaturalist.org"),
	}
	if len(k.OIDCScopes) == 0 {
		k.OIDCScopes = []string{"openid", "profile", "email"}
	}

	if k.SessionSecret == "" {
		if !k.AuthDev {
			return k, fmt.Errorf("SESSION_SECRET fehlt (mindestens 32 Zeichen; erzeugen mit: openssl rand -base64 32)")
		}
		k.SessionSecret = "nur-fuer-die-lokale-entwicklung-nicht-produktiv"
	}
	if !k.AuthDev {
		if k.OIDCIssuer == "" || k.OIDCClientID == "" {
			return k, fmt.Errorf("OIDC ist nicht konfiguriert: OIDC_ISSUER und OIDC_CLIENT_ID setzen (oder AUTH_DEV=1 für lokale Tests)")
		}
	}
	if err := os.MkdirAll(k.DatenOrdner, 0o750); err != nil {
		return k, fmt.Errorf("Datenordner anlegen: %w", err)
	}
	if err := os.MkdirAll(k.BilderPfad(), 0o750); err != nil {
		return k, fmt.Errorf("Bilderordner anlegen: %w", err)
	}
	return k, nil
}

func (k Konfig) BilderPfad() string { return k.DatenOrdner + "/fotos" }
func (k Konfig) DBpfad() string     { return k.DatenOrdner + "/vogelhaus.db" }

// SitzungsDauer: wie lange man angemeldet bleibt.
const SitzungsDauer = 14 * 24 * time.Hour
