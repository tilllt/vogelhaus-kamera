package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Foto struct {
	ID             int64
	Datei          string
	Haus           string
	Groesse        int64
	EmpfangenAm    time.Time
	Art            string
	ArtWiss        string
	ArtKonfidenz   float64
	ArtQuelle      string
	ArtStatus      string // offen | vorschlag | bestaetigt | fehler | kein_anbieter
	ArtFehler      string
	Notiz          string
	ErkanntAm      *time.Time
}

type Sitzung struct {
	TokenHash string
	Sub       string
	Email     string
	Name      string
	Gruppen   []string
	CSRF      string
	Ablauf    time.Time
	IDToken   string
}

func StoreOeffnen(pfad string) (*Store, error) {
	dsn := "file:" + pfad + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("Schema anlegen: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Schliessen() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS fotos (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  datei TEXT NOT NULL UNIQUE,
  haus TEXT NOT NULL DEFAULT '',
  groesse INTEGER NOT NULL,
  empfangen_am INTEGER NOT NULL,
  art TEXT NOT NULL DEFAULT '',
  art_wissenschaftlich TEXT NOT NULL DEFAULT '',
  art_konfidenz REAL NOT NULL DEFAULT 0,
  art_quelle TEXT NOT NULL DEFAULT '',
  art_status TEXT NOT NULL DEFAULT 'offen',
  art_fehler TEXT NOT NULL DEFAULT '',
  notiz TEXT NOT NULL DEFAULT '',
  erkannt_am INTEGER
);
CREATE INDEX IF NOT EXISTS idx_fotos_empfangen ON fotos(empfangen_am DESC);
CREATE INDEX IF NOT EXISTS idx_fotos_status ON fotos(art_status);

CREATE TABLE IF NOT EXISTS sitzungen (
  token_hash TEXT PRIMARY KEY,
  sub TEXT NOT NULL,
  email TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  gruppen TEXT NOT NULL DEFAULT '[]',
  csrf TEXT NOT NULL,
  ablauf INTEGER NOT NULL,
  id_token TEXT NOT NULL DEFAULT ''
  );

CREATE TABLE IF NOT EXISTS einstellungen (
  schluessel TEXT PRIMARY KEY,
  wert TEXT NOT NULL
);
`

// --- Einstellungen (BYOK) -------------------------------------------------

func (s *Store) EinstellungHolen(schluessel string) (string, bool, error) {
	var wert string
	err := s.db.QueryRow(`SELECT wert FROM einstellungen WHERE schluessel=?`, schluessel).Scan(&wert)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return wert, true, nil
}

func (s *Store) EinstellungSetzen(schluessel, wert string) error {
	_, err := s.db.Exec(`INSERT INTO einstellungen(schluessel, wert) VALUES(?,?)
		ON CONFLICT(schluessel) DO UPDATE SET wert=excluded.wert`, schluessel, wert)
	return err
}

func (s *Store) EinstellungLoeschen(schluessel string) error {
	_, err := s.db.Exec(`DELETE FROM einstellungen WHERE schluessel=?`, schluessel)
	return err
}

// --- Fotos ----------------------------------------------------------------

func (s *Store) FotoAnlegen(ctx context.Context, datei, haus string, groesse int64, empfangen time.Time) (*Foto, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO fotos(datei, haus, groesse, empfangen_am, art_status)
		VALUES(?,?,?,?, 'offen')`, datei, haus, groesse, empfangen.Unix())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.FotoNachID(ctx, id)
}

func (s *Store) FotoNachID(ctx context.Context, id int64) (*Foto, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, datei, haus, groesse, empfangen_am, art, art_wissenschaftlich,
		art_konfidenz, art_quelle, art_status, art_fehler, notiz, erkannt_am FROM fotos WHERE id=?`, id)
	return fotoScannen(row)
}

type rowScanner interface{ Scan(dest ...any) error }

func fotoScannen(row rowScanner) (*Foto, error) {
	var f Foto
	var empfangen int64
	var erkannt sql.NullInt64
	err := row.Scan(&f.ID, &f.Datei, &f.Haus, &f.Groesse, &empfangen, &f.Art, &f.ArtWiss,
		&f.ArtKonfidenz, &f.ArtQuelle, &f.ArtStatus, &f.ArtFehler, &f.Notiz, &erkannt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.EmpfangenAm = time.Unix(empfangen, 0)
	if erkannt.Valid {
		t := time.Unix(erkannt.Int64, 0)
		f.ErkanntAm = &t
	}
	return &f, nil
}

type SuchFilter struct {
	Q        string
	Von      time.Time // null = offen
	Bis      time.Time
	Haus     string
	Status   string
	Seite    int
	ProSeite int
}

func (s *Store) FotosSuchen(ctx context.Context, f SuchFilter) ([]Foto, int, error) {
	if f.ProSeite <= 0 {
		f.ProSeite = 24
	}
	if f.Seite <= 0 {
		f.Seite = 1
	}
	wo := []string{"1=1"}
	args := []any{}
	for _, wort := range strings.Fields(strings.ToLower(f.Q)) {
		wo = append(wo, `(lower(art) LIKE ? OR lower(art_wissenschaftlich) LIKE ? OR lower(haus) LIKE ?
			OR lower(notiz) LIKE ? OR lower(datei) LIKE ?)`)
		muster := "%" + wort + "%"
		args = append(args, muster, muster, muster, muster, muster)
	}
	if !f.Von.IsZero() {
		wo = append(wo, "empfangen_am >= ?")
		args = append(args, f.Von.Unix())
	}
	if !f.Bis.IsZero() {
		wo = append(wo, "empfangen_am < ?")
		args = append(args, f.Bis.Unix())
	}
	if f.Haus != "" {
		wo = append(wo, "haus = ?")
		args = append(args, f.Haus)
	}
	if f.Status != "" {
		wo = append(wo, "art_status = ?")
		args = append(args, f.Status)
	}
	where := strings.Join(wo, " AND ")

	var gesamt int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM fotos WHERE "+where, args...).Scan(&gesamt); err != nil {
		return nil, 0, err
	}

	q := `SELECT id, datei, haus, groesse, empfangen_am, art, art_wissenschaftlich, art_konfidenz,
		art_quelle, art_status, art_fehler, notiz, erkannt_am FROM fotos WHERE ` + where +
		` ORDER BY empfangen_am DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, f.ProSeite, (f.Seite-1)*f.ProSeite)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Foto
	for rows.Next() {
		foto, err := fotoScannen(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *foto)
	}
	return out, gesamt, rows.Err()
}

func (s *Store) Haeuser(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT haus FROM fotos WHERE haus <> '' ORDER BY haus`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) FotoArtSetzen(ctx context.Context, id int64, art, wiss string, konfidenz float64, quelle, status string) error {
	var erkannt any = time.Now().Unix()
	if status == "bestaetigt" {
		erkannt = time.Now().Unix()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE fotos SET art=?, art_wissenschaftlich=?, art_konfidenz=?,
		art_quelle=?, art_status=?, art_fehler='', erkannt_am=? WHERE id=?`, art, wiss, konfidenz, quelle, status, erkannt, id)
	return err
}

func (s *Store) FotoFehlerSetzen(ctx context.Context, id int64, status, fehler string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE fotos SET art_status=?, art_fehler=?, art_quelle='' WHERE id=?`, status, fehler, id)
	return err
}

func (s *Store) FotoNotizSetzen(ctx context.Context, id int64, notiz string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE fotos SET notiz=? WHERE id=?`, notiz, id)
	return err
}

func (s *Store) FotoLoeschen(ctx context.Context, id int64) (datei string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT datei FROM fotos WHERE id=?`, id).Scan(&datei)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM fotos WHERE id=?`, id)
	return datei, err
}

// --- Sitzungen ------------------------------------------------------------

func (s *Store) SitzungAnlegen(ctx context.Context, sz Sitzung) error {
	gruppen, _ := json.Marshal(sz.Gruppen)
	_, err := s.db.ExecContext(ctx, `INSERT INTO sitzungen(token_hash, sub, email, name, gruppen, csrf, ablauf, id_token)
		VALUES(?,?,?,?,?,?,?,?)`, sz.TokenHash, sz.Sub, sz.Email, sz.Name, string(gruppen), sz.CSRF, sz.Ablauf.Unix(), sz.IDToken)
	return err
}

func (s *Store) SitzungHolen(ctx context.Context, tokenHash string) (*Sitzung, error) {
	var sz Sitzung
	var gruppen string
	var ablauf int64
	err := s.db.QueryRowContext(ctx, `SELECT token_hash, sub, email, name, gruppen, csrf, ablauf, id_token
		FROM sitzungen WHERE token_hash=?`, tokenHash).Scan(&sz.TokenHash, &sz.Sub, &sz.Email, &sz.Name, &gruppen, &sz.CSRF, &ablauf, &sz.IDToken)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(gruppen), &sz.Gruppen)
	sz.Ablauf = time.Unix(ablauf, 0)
	if time.Now().After(sz.Ablauf) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sitzungen WHERE token_hash=?`, tokenHash)
		return nil, nil
	}
	return &sz, nil
}

func (s *Store) SitzungLoeschen(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sitzungen WHERE token_hash=?`, tokenHash)
	return err
}

func (s *Store) SitzungenAufraeumen(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sitzungen WHERE ablauf < ?`, time.Now().Unix())
	return err
}
