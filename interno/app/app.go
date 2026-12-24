package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/lib/pq"
)

//go:embed migracoes/*.sql
var migracoes embed.FS

type Opcoes struct {
	DB         *sql.DB
	Site       fs.FS
	URL        string
	AdminEmail string
	PastaLog   string
	Email      EmailConfig
	Zap        ZapConfig
	ConfiaIP   bool
	NoRender   bool
	TempoVez   time.Duration
}

type App struct {
	Opcoes
	fuso   *time.Location
	log    *Log
	limite *limitador
}

func Novo(o Opcoes) (*App, error) {
	fuso, err := time.LoadLocation("America/Bahia")
	if err != nil {
		return nil, err
	}
	if o.TempoVez == 0 {
		o.TempoVez = time.Minute
	}
	o.URL = strings.TrimRight(o.URL, "/")
	a := &App{Opcoes: o, fuso: fuso, limite: novoLimitador()}
	a.log = &Log{pasta: o.PastaLog, db: o.DB, fuso: fuso}
	return a, nil
}

func (a *App) Migrar(ctx context.Context) error {
	return a.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(4242)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migracoes (nome text PRIMARY KEY)`); err != nil {
			return err
		}
		arquivos, err := fs.Glob(migracoes, "migracoes/*.sql")
		if err != nil {
			return err
		}
		for _, nome := range arquivos {
			var feita bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM migracoes WHERE nome = $1)`, nome).Scan(&feita); err != nil {
				return err
			}
			if feita {
				continue
			}
			conteudo, err := migracoes.ReadFile(nome)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(conteudo)); err != nil {
				return fmt.Errorf("%s: %w", nome, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO migracoes VALUES ($1)`, nome); err != nil {
				return err
			}
		}
		if a.AdminEmail != "" {
			_, err = tx.ExecContext(ctx, `INSERT INTO admins (email) SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM admins)`, strings.ToLower(a.AdminEmail))
		}
		return err
	})
}

func (a *App) Rotina(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if err := a.expirarPedidos(ctx); err != nil && ctx.Err() == nil {
			a.log.Registrar("ERRO", codigoCurto(), "rotina de expiração", err.Error())
		}
		for _, q := range []string{
			`DELETE FROM fila WHERE criado_em < now() - interval '1 day'`,
			`DELETE FROM admin_sessoes WHERE expira_em < now()`,
			`DELETE FROM admin_convites WHERE expira_em < now()`,
			`DELETE FROM erros WHERE quando < now() - interval '90 days'`,
		} {
			if _, err := a.DB.ExecContext(ctx, q); err != nil && ctx.Err() == nil {
				a.log.Registrar("ERRO", codigoCurto(), "rotina de limpeza", err.Error())
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) agora() time.Time { return time.Now().In(a.fuso) }

func (a *App) local(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	l := t.In(a.fuso)
	return &l
}

func (a *App) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type consulta interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type Falha struct {
	Status   int    `json:"-"`
	Tipo     string `json:"tipo"`
	Mensagem string `json:"mensagem"`
	Dados    any    `json:"dados,omitempty"`
}

func (f *Falha) Error() string { return f.Mensagem }

func falha(status int, tipo, msg string) *Falha {
	return &Falha{Status: status, Tipo: tipo, Mensagem: msg}
}

func sobreposicao(err error) bool {
	var e *pq.Error
	return errors.As(err, &e) && e.Code == "23P01"
}

type rota func(w http.ResponseWriter, r *http.Request) (any, error)

func (a *App) api(h rota) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		defer func() {
			if p := recover(); p != nil {
				a.responderErro(w, r, fmt.Errorf("pane: %v\n%s", p, debug.Stack()))
			}
		}()
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		v, err := h(w, r)
		if err != nil {
			a.responderErro(w, r, err)
			return
		}
		if v == nil {
			v = map[string]bool{"ok": true}
		}
		responder(w, 200, v)
	}
}

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (a *App) responderErro(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		return
	}
	cod := codigoCurto()
	var f *Falha
	if errors.As(err, &f) {
		if f.Status != 401 {
			a.log.Registrar("AVISO", cod, r.Pattern, f.Tipo+": "+f.Mensagem)
		}
		responder(w, f.Status, map[string]any{"erro": f, "codigo": cod})
		return
	}
	a.log.Registrar("ERRO", cod, r.Pattern, err.Error())
	responder(w, 500, map[string]any{"codigo": cod, "erro": falha(500, "interno",
		"Não foi possível concluir por uma falha no sistema. Tente de novo em instantes. Se continuar, informe o código "+cod+" à igreja.")})
}

func ler(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return falha(415, "formato", "O envio precisa ser em JSON.")
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return falha(400, "formato", "Os dados enviados não puderam ser lidos. Atualize a página e tente de novo.")
	}
	return nil
}

func aleatorio(bytes int) string {
	b := make([]byte, bytes)
	rand.Read(b)
	return hex.EncodeToString(b)
}

const alfabeto = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func codigoDe(n int) string {
	var s strings.Builder
	for s.Len() < n {
		b := make([]byte, 1)
		rand.Read(b)
		if int(b[0]) < 256/len(alfabeto)*len(alfabeto) {
			s.WriteByte(alfabeto[int(b[0])%len(alfabeto)])
		}
	}
	return s.String()
}

func codigoCurto() string { return codigoDe(6) }

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
