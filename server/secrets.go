package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// SchluesselAbgeleitet macht aus dem Sitzungsgeheimnis einen 32-Byte-Schluessel
// für die Verschlüsselung der BYOK-Schlüssel in der Datenbank.
func SchluesselAbgeleitet(secret string) []byte {
	h := sha256.Sum256([]byte("vogelhaus-byok-v1:" + secret))
	return h[:]
}

// Verschluesseln liefert "enc:<base64(nonce|ciphertext)>".
func Verschluesseln(key []byte, klartext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(klartext), nil)
	return "enc:" + base64.StdEncoding.EncodeToString(append(nonce, ct...)), nil
}

// Entschluesseln ist die Gegenrichtung. Klartext ohne "enc:" wird unverändert
// zurückgegeben (z. B. wenn ein Wert direkt in der Umgebung stand).
func Entschluesseln(key []byte, wert string) (string, error) {
	if !strings.HasPrefix(wert, "enc:") {
		return wert, nil
	}
	roh, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(wert, "enc:"))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(roh) < gcm.NonceSize() {
		return "", errors.New("verschluesselter Wert ist zu kurz")
	}
	nonce, ct := roh[:gcm.NonceSize()], roh[gcm.NonceSize():]
	klar, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("entschluesseln fehlgeschlagen (falscher SESSION_SECRET?): %w", err)
	}
	return string(klar), nil
}

// Maskieren zeigt nur die letzten vier Zeichen eines Geheimnisses.
func Maskieren(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return "…"
	}
	return "…" + string(r[len(r)-4:])
}
