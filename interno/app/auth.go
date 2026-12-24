package app

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	cookieAdmin   = "sessao_admin"
	duracaoSessao = 12 * time.Hour
	maxAdmins     = 2
	voltas        = 600_000
)

type Admin struct {
	ID    int
	Email string
}

func gerarHash(senha string) (string, error) {
	sal := make([]byte, 16)
	rand.Read(sal)
	k, err := pbkdf2.Key(sha256.New, senha, sal, voltas, 32)
	return hex.EncodeToString(sal) + "$" + hex.EncodeToString(k), err
}

func conferirHash(guardado, senha string) bool {
	s, k, _ := strings.Cut(guardado, "$")
	sal, _ := hex.DecodeString(s)
	certo, _ := hex.DecodeString(k)
	if len(sal) == 0 || len(certo) == 0 {
		sal, certo = make([]byte, 16), make([]byte, 32)
	}
	tentado, err := pbkdf2.Key(sha256.New, senha, sal, voltas, 32)
	return err == nil && guardado != "" && subtle.ConstantTimeCompare(certo, tentado) == 1
}

type limitador struct {
	mu sync.Mutex
	m  map[string][]time.Time
}

func novoLimitador() *limitador { return &limitador{m: map[string][]time.Time{}} }

func (l *limitador) permitir(chave string, max int, janela time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	corte := time.Now().Add(-janela)
	if len(l.m) > 10_000 {
		clear(l.m)
	}
	var v []time.Time
	for _, t := range l.m[chave] {
		if t.After(corte) {
			v = append(v, t)
		}
	}
	if len(v) >= max {
		l.m[chave] = v
		return false
	}
	l.m[chave] = append(v, time.Now())
	return true
}

func (a *App) ip(r *http.Request) string {
	if a.NoRender {
		if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); ip != "" {
			return ip
		}
	}
	if a.ConfiaIP {
		partes := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(partes[len(partes)-1]); ip != "" {
			return ip
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (a *App) admin(r *http.Request) *Admin {
	c, err := r.Cookie(cookieAdmin)
	if err != nil || c.Value == "" {
		return nil
	}
	var ad Admin
	err = a.DB.QueryRowContext(r.Context(), `SELECT a.id, a.email FROM admin_sessoes s JOIN admins a ON a.id = s.admin_id WHERE s.token_hash = $1 AND s.expira_em > now()`, hash(c.Value)).Scan(&ad.ID, &ad.Email)
	if err != nil {
		return nil
	}
	return &ad
}

func (a *App) soAdmin(h rota) http.HandlerFunc {
	return a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if a.admin(r) == nil {
			return nil, falha(401, "acesso", "Entre como administrador para continuar.")
		}
		return h(w, r)
	})
}

func (a *App) abrirSessao(ctx context.Context, w http.ResponseWriter, adminID int) error {
	t := aleatorio(32)
	if _, err := a.DB.ExecContext(ctx, `INSERT INTO admin_sessoes VALUES ($1, $2, $3)`, hash(t), adminID, time.Now().Add(duracaoSessao)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieAdmin, Value: t, Path: "/", MaxAge: int(duracaoSessao.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(a.URL, "https://")})
	return nil
}

func (a *App) entrar(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Email, Senha string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(d.Email))
	if !a.limite.permitir("login:"+a.ip(r), 10, 15*time.Minute) || !a.limite.permitir("login:"+email, 10, 15*time.Minute) {
		return nil, falha(429, "acesso", "Muitas tentativas. Aguarde 15 minutos e tente de novo.")
	}
	var id int
	var guardado sql.NullString
	err := a.DB.QueryRowContext(r.Context(), `SELECT id, senha_hash FROM admins WHERE email = $1`, email).Scan(&id, &guardado)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if len(d.Senha) > 200 || !conferirHash(guardado.String, d.Senha) {
		return nil, falha(403, "acesso", "E-mail ou senha incorretos. Se é seu primeiro acesso, use o link para criar a senha.")
	}
	return map[string]string{"email": email}, a.abrirSessao(r.Context(), w, id)
}

func (a *App) sair(w http.ResponseWriter, r *http.Request) (any, error) {
	if c, err := r.Cookie(cookieAdmin); err == nil {
		if _, err := a.DB.ExecContext(r.Context(), `DELETE FROM admin_sessoes WHERE token_hash = $1`, hash(c.Value)); err != nil {
			return nil, err
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieAdmin, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	return nil, nil
}

func (a *App) Convite(ctx context.Context, email string) (string, error) {
	var id int
	err := a.DB.QueryRowContext(ctx, `SELECT id FROM admins WHERE email = $1`, strings.ToLower(strings.TrimSpace(email))).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", falha(404, "admin", "Este e-mail não é de um administrador.")
	}
	if err != nil {
		return "", err
	}
	t := aleatorio(32)
	if _, err := a.DB.ExecContext(ctx, `INSERT INTO admin_convites VALUES ($1, $2, $3)`, hash(t), id, time.Now().Add(24*time.Hour)); err != nil {
		return "", err
	}
	return a.URL + "/criar-senha#" + t, nil
}

func (a *App) pedirAcesso(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Email string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	if !a.Email.Ativo() {
		return nil, falha(409, "email_desligado", "O envio de e-mails ainda não foi configurado. No servidor, gere o link com o comando: convite SEU-EMAIL")
	}
	if !a.limite.permitir("acesso:"+a.ip(r), 5, time.Hour) {
		return nil, falha(429, "acesso", "Muitos pedidos de link. Aguarde uma hora e tente de novo.")
	}
	link, err := a.Convite(r.Context(), d.Email)
	var f *Falha
	if err != nil && !errors.As(err, &f) {
		return nil, err
	}
	if err == nil {
		a.enviar(strings.ToLower(strings.TrimSpace(d.Email)), "Crie sua senha de administrador", "Use o link abaixo para criar sua senha. Ele vale por 24 horas.\n\n"+link+"\n\nSe você não pediu este link, ignore este e-mail.")
	}
	return map[string]string{"mensagem": "Se este e-mail for de um administrador, o link chega em alguns minutos."}, nil
}

func (a *App) criarSenha(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Token, Senha string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	if n := len([]rune(d.Senha)); n < 10 || len(d.Senha) > 200 {
		return nil, falha(400, "senha", "A senha precisa ter pelo menos 10 caracteres.")
	}
	h, err := gerarHash(d.Senha)
	if err != nil {
		return nil, err
	}
	var id int
	err = a.tx(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		err := tx.QueryRowContext(ctx, `DELETE FROM admin_convites WHERE token_hash = $1 AND expira_em > now() RETURNING admin_id`, hash(d.Token)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return falha(410, "convite", "Este link já foi usado ou venceu. Peça um novo na tela de entrada.")
		}
		if err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM admin_sessoes WHERE admin_id = $1`, `DELETE FROM admin_convites WHERE admin_id = $1`} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE admins SET senha_hash = $2 WHERE id = $1`, id, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	return nil, a.abrirSessao(r.Context(), w, id)
}

func (a *App) listarAdmins(w http.ResponseWriter, r *http.Request) (any, error) {
	linhas, err := a.DB.QueryContext(r.Context(), `SELECT id, email, senha_hash IS NOT NULL FROM admins ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := []map[string]any{}
	for linhas.Next() {
		var id int
		var email string
		var ativo bool
		if err := linhas.Scan(&id, &email, &ativo); err != nil {
			return nil, err
		}
		lista = append(lista, map[string]any{"id": id, "email": email, "ativo": ativo})
	}
	return lista, linhas.Err()
}

func (a *App) convidarAdmin(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Email string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(d.Email))
	if err := validarEmail(email); err != nil {
		return nil, err
	}
	err := a.tx(r.Context(), func(tx *sql.Tx) error {
		var n int
		if _, err := tx.ExecContext(r.Context(), `LOCK TABLE admins IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM admins WHERE email <> $1`, email).Scan(&n); err != nil {
			return err
		}
		if n >= maxAdmins {
			return falha(409, "admin", fmt.Sprintf("O sistema aceita %d administradores. Remova o outro antes de convidar uma nova pessoa.", maxAdmins))
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO admins (email) VALUES ($1) ON CONFLICT DO NOTHING`, email)
		return err
	})
	if err != nil {
		return nil, err
	}
	link, err := a.Convite(r.Context(), email)
	if err != nil {
		return nil, err
	}
	if a.Email.Ativo() {
		a.enviar(email, "Você foi convidado para administrar as reservas", "Use o link abaixo para criar sua senha. Ele vale por 24 horas.\n\n"+link)
		return map[string]string{"mensagem": "Convite enviado para " + email + "."}, nil
	}
	return map[string]string{"mensagem": "Envie este link para a pessoa criar a senha. Ele vale por 24 horas.", "link": link}, nil
}

func (a *App) removerAdmin(w http.ResponseWriter, r *http.Request) (any, error) {
	eu := a.admin(r)
	if eu == nil || r.PathValue("id") == fmt.Sprint(eu.ID) {
		return nil, falha(409, "admin", "Você não pode remover a sua própria conta.")
	}
	_, err := a.DB.ExecContext(r.Context(), `DELETE FROM admins WHERE id = $1`, idDe(r))
	return nil, err
}
