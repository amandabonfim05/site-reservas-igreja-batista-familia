package app

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
)

const (
	formatoLocal     = "2006-01-02T15:04"
	formatoDia       = "2006-01-02"
	prazoRecorrente  = 2 * 24 * time.Hour
	prazoForaDoHorio = 7 * 24 * time.Hour
	mesesRecorrente  = 6
	mesesAntecedendo = 12
)

type Config struct {
	Abre   int `json:"abre"`
	Fecha  int `json:"fecha"`
	Limite int `json:"limite"`
}

type Sala struct {
	ID       int    `json:"id"`
	Predio   string `json:"predio"`
	Nome     string `json:"nome"`
	Liberada bool   `json:"liberada"`
}

func (s Sala) Completo() string {
	switch s.Predio {
	case "antigo":
		return "Templo Antigo – " + s.Nome
	case "novo":
		return "Templo Novo – " + s.Nome
	}
	return "Templo – " + s.Nome
}

func (a *App) config(ctx context.Context, q consulta) (c Config, err error) {
	err = q.QueryRowContext(ctx, `SELECT abre, fecha, limite_sem_aprovacao FROM config`).Scan(&c.Abre, &c.Fecha, &c.Limite)
	return
}

func (a *App) salas(ctx context.Context, q consulta) ([]Sala, error) {
	linhas, err := q.QueryContext(ctx, `SELECT id, predio, nome, liberada FROM salas ORDER BY ordem`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := []Sala{}
	for linhas.Next() {
		var s Sala
		if err := linhas.Scan(&s.ID, &s.Predio, &s.Nome, &s.Liberada); err != nil {
			return nil, err
		}
		lista = append(lista, s)
	}
	return lista, linhas.Err()
}

func (a *App) sala(ctx context.Context, q consulta, id int) (Sala, error) {
	todas, err := a.salas(ctx, q)
	if err != nil {
		return Sala{}, err
	}
	for _, s := range todas {
		if s.ID == id {
			return s, nil
		}
	}
	return Sala{}, falha(404, "sala", "Esta sala não existe.")
}

func minuto(t time.Time) int { return t.Hour()*60 + t.Minute() }

func hora(m int) string {
	if m%60 == 0 {
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%02d", m/60, m%60)
}

func (a *App) lerHorario(inicio, fim string) (i, f time.Time, err error) {
	i, e1 := time.ParseInLocation(formatoLocal, inicio, a.fuso)
	f, e2 := time.ParseInLocation(formatoLocal, fim, a.fuso)
	if e1 != nil || e2 != nil {
		return i, f, falha(400, "horario", "Escolha a data, o início e o fim da reserva.")
	}
	return i, f, nil
}

func (a *App) validar(ctx context.Context, q consulta, salaID int, ini, fim time.Time, admin, forcar bool) (Sala, error) {
	s, err := a.sala(ctx, q, salaID)
	if err != nil {
		return s, err
	}
	if !s.Liberada {
		return s, falha(409, "sala_bloqueada", s.Completo()+" ainda não está liberada para reserva.")
	}
	c, err := a.config(ctx, q)
	if err != nil {
		return s, err
	}
	mi, mf := minuto(ini), minuto(fim)
	if mf == 0 && fim.Sub(ini) <= 24*time.Hour {
		mf = 1440
	}
	agora := a.agora()
	switch {
	case !fim.After(ini) || (mf != 1440 && ini.Format(formatoDia) != fim.Format(formatoDia)):
		return s, falha(400, "horario", "O fim precisa ser depois do início, no mesmo dia.")
	case mi%30 != 0 || mf%30 != 0:
		return s, falha(400, "horario", "Os horários vão de meia em meia hora. Escolha, por exemplo, 14:00 ou 14:30.")
	case mi < c.Abre || mf > c.Fecha:
		return s, falha(400, "horario", fmt.Sprintf("As reservas vão das %s às %s.", hora(c.Abre), hora(c.Fecha)))
	case !ini.After(agora):
		return s, falha(400, "horario", "Este horário já passou. Escolha outro.")
	case ini.After(agora.AddDate(0, mesesAntecedendo, 0)):
		return s, falha(400, "horario", fmt.Sprintf("Só é possível reservar com até %d meses de antecedência.", mesesAntecedendo))
	}
	if admin && forcar {
		return s, nil
	}
	linhas, err := q.QueryContext(ctx, `SELECT motivo, inicio, fim FROM bloqueios_fixos WHERE sala_id = $1 AND dia_semana = $2 AND inicio < $4 AND fim > $3 ORDER BY inicio`, salaID, int(ini.Weekday()), mi, mf)
	if err != nil {
		return s, err
	}
	defer linhas.Close()
	if linhas.Next() {
		var motivo string
		var bi, bf int
		if err := linhas.Scan(&motivo, &bi, &bf); err != nil {
			return s, err
		}
		return s, falha(409, "bloqueio_fixo", fmt.Sprintf("%s fica reservado das %s às %s: %s.", s.Completo(), hora(bi), hora(bf), motivo))
	}
	return s, linhas.Err()
}

func lerPessoa(nome, email string) (string, string, error) {
	nome = strings.Join(strings.FieldsFunc(nome, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	email = strings.ToLower(strings.TrimSpace(email))
	if n := len([]rune(nome)); n < 3 || n > 80 {
		return "", "", falha(400, "nome", "Informe seu nome completo, com até 80 letras.")
	}
	if err := validarEmail(email); err != nil {
		return "", "", err
	}
	return nome, email, nil
}

func validarEmail(email string) error {
	e, err := mail.ParseAddress(email)
	if err != nil || e.Address != email || len(email) > 200 || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return falha(400, "email", "Confira o e-mail. Ele precisa ser parecido com nome@exemplo.com.")
	}
	return nil
}

var diasSemana = []string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}

func (a *App) extenso(ini, fim time.Time) string {
	ini, fim = ini.In(a.fuso), fim.In(a.fuso)
	return fmt.Sprintf("%s, %s, das %s às %s", diasSemana[ini.Weekday()], ini.Format("02/01/2006"), ini.Format("15:04"), fim.Format("15:04"))
}
