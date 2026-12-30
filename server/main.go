package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "nur /healthz pruefen und beenden (fuer Docker HEALTHCHECK)")
	flag.Parse()

	if *healthcheck {
		os.Exit(healthcheckLauf())
	}

	log.SetFlags(log.LstdFlags)
	k, err := KonfigLaden()
	if err != nil {
		log.Fatalf("Konfiguration: %v", err)
	}

	ctx, abbrechen := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer abbrechen()

	app, err := AppNeu(ctx, k)
	if err != nil {
		log.Fatalf("Start: %v", err)
	}
	defer app.Store.Schliessen()
	_ = app.Store.SitzungenAufraeumen(ctx)
	app.Erkennung.Starte(ctx)

	srv := &http.Server{
		Addr:              k.Adresse,
		Handler:           app.Mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("Vogelhaus-Server laeuft auf %s (Basis-URL %s, AUTH_DEV=%v)", k.Adresse, k.BasisURL, k.AuthDev)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Beende ...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func healthcheckLauf() int {
	adresse := strings.TrimSpace(os.Getenv("ADRESSE"))
	if adresse == "" {
		adresse = ":8090"
	}
	if strings.HasPrefix(adresse, ":") {
		adresse = "127.0.0.1" + adresse
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://%s/healthz", adresse))
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: HTTP", resp.StatusCode)
		return 1
	}
	return 0
}
