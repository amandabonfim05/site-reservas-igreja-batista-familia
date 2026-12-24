package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Aviso struct {
	ID     int     `json:"id"`
	Titulo string  `json:"titulo"`
	Texto  string  `json:"texto"`
	Ate    *string `json:"ate"`
}

func (a *App) inicio(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	c, err := a.config(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	salas, err := a.salas(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	linhas, err := a.DB.QueryContext(ctx, `SELECT id, titulo, texto, to_char(ate, 'YYYY-MM-DD') FROM avisos WHERE ate IS NULL OR ate >= $1::date ORDER BY id DESC`, a.agora().Format(formatoDia))
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	avisos := []Aviso{}
	for linhas.Next() {
		var v Aviso
		if err := linhas.Scan(&v.ID, &v.Titulo, &v.Texto, &v.Ate); err != nil {
			return nil, err
		}
		avisos = append(avisos, v)
	}
	if err := linhas.Err(); err != nil {
		return nil, err
	}
	var eu any
	if ad := a.admin(r); ad != nil {
		eu = map[string]any{"email": ad.Email}
	}
	return map[string]any{"config": c, "salas": salas, "avisos": avisos, "admin": eu, "agora": a.agora().Format(formatoLocal), "email_ativo": a.Email.Ativo()}, nil
}

func (a *App) painel(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	if err := a.expirarPedidos(ctx); err != nil {
		return nil, err
	}
	admin := a.admin(r) != nil
	agora := a.agora()
	hoje := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, a.fuso)
	domingo := hoje.AddDate(0, 0, -int(hoje.Weekday()))
	salas, err := a.salas(ctx, a.DB)
	if err != nil {
		return nil, err
	}

	type situacao struct {
		ID       int    `json:"id"`
		Nome     string `json:"nome"`
		Situacao string `json:"situacao"`
		Detalhe  string `json:"detalhe"`
	}
	lista := []situacao{}
	ocupadas, disponiveis, liberadas, bloqueadas := 0, 0, 0, 0
	for _, s := range salas {
		x := situacao{ID: s.ID, Nome: s.Completo()}
		if !s.Liberada {
			x.Situacao, x.Detalhe = "em_breve", "Ainda não disponível para reserva"
			bloqueadas++
			lista = append(lista, x)
			continue
		}
		linhas, err := a.DB.QueryContext(ctx, `SELECT inicio, fim FROM (
			SELECT inicio, fim FROM ocorrencias WHERE ativa AND sala_id = $1 AND fim > $2 AND inicio < $3
			UNION ALL SELECT $4::timestamptz + inicio * interval '1 minute', $4::timestamptz + fim * interval '1 minute' FROM bloqueios_fixos WHERE sala_id = $1 AND dia_semana = $5
			) t WHERE fim > $2 ORDER BY inicio`, s.ID, agora, hoje.AddDate(0, 0, 1), hoje, int(hoje.Weekday()))
		if err != nil {
			return nil, err
		}
		var ate time.Time
		for linhas.Next() {
			var i, f time.Time
			if err := linhas.Scan(&i, &f); err != nil {
				linhas.Close()
				return nil, err
			}
			if (!i.After(agora) || (!ate.IsZero() && !i.After(ate))) && f.After(ate) {
				ate = f
			}
		}
		if err := linhas.Err(); err != nil {
			return nil, err
		}
		var n int
		if err := a.DB.QueryRowContext(ctx, `SELECT count(*) FROM ocorrencias WHERE ativa AND sala_id = $1 AND inicio >= $2 AND inicio < $3`, s.ID, domingo, domingo.AddDate(0, 0, 7)).Scan(&n); err != nil {
			return nil, err
		}
		switch n {
		case 0:
			x.Situacao, x.Detalhe = "livre", "Sem reservas na semana"
			disponiveis++
		case 1:
			x.Situacao, x.Detalhe = "agendada", "1 reserva na semana"
		default:
			x.Situacao, x.Detalhe = "agendada", fmt.Sprintf("%d reservas na semana", n)
		}
		liberadas++
		if !ate.IsZero() {
			x.Detalhe += ". Ocupada agora, até " + ate.In(a.fuso).Format("15:04")
			ocupadas++
		}
		lista = append(lista, x)
	}

	var pessoas, semana, pendentes int
	if err := a.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(DISTINCT p.email) FROM pedidos p JOIN ocorrencias o ON o.pedido_id = p.id AND o.ativa),
		(SELECT count(*) FROM ocorrencias WHERE ativa AND inicio >= $1 AND inicio < $2),
		(SELECT count(*) FROM pedidos WHERE status = 'pendente')`, domingo, domingo.AddDate(0, 0, 7)).Scan(&pessoas, &semana, &pendentes); err != nil {
		return nil, err
	}

	type recente struct {
		Nome     string    `json:"nome,omitempty"`
		Sala     string    `json:"sala"`
		Inicio   time.Time `json:"inicio"`
		Fim      time.Time `json:"fim"`
		Pendente bool      `json:"pendente"`
		Datas    int       `json:"datas"`
	}
	linhas, err := a.DB.QueryContext(ctx, `SELECT p.nome, s.predio, s.nome, o.inicio, o.fim, p.status = 'pendente', o.n FROM pedidos p
		JOIN LATERAL (SELECT sala_id, inicio, fim, count(*) OVER () n FROM ocorrencias WHERE pedido_id = p.id AND ativa ORDER BY inicio LIMIT 1) o ON true
		JOIN salas s ON s.id = o.sala_id ORDER BY p.id DESC LIMIT 6`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	recentes := []recente{}
	for linhas.Next() {
		var x recente
		var s Sala
		if err := linhas.Scan(&x.Nome, &s.Predio, &s.Nome, &x.Inicio, &x.Fim, &x.Pendente, &x.Datas); err != nil {
			return nil, err
		}
		if !admin {
			x.Nome = ""
		}
		x.Sala, x.Inicio, x.Fim = s.Completo(), x.Inicio.In(a.fuso), x.Fim.In(a.fuso)
		recentes = append(recentes, x)
	}
	return map[string]any{"ocupadas": ocupadas, "disponiveis": disponiveis, "liberadas": liberadas, "bloqueadas": bloqueadas,
		"semana_de": domingo.Format(formatoDia), "semana_ate": domingo.AddDate(0, 0, 6).Format(formatoDia),
		"pessoas": pessoas, "semana": semana, "pendentes": pendentes, "salas": lista, "recentes": recentes}, linhas.Err()
}

type Bloco struct {
	Sala   int       `json:"sala"`
	Inicio time.Time `json:"inicio"`
	Fim    time.Time `json:"fim"`
	Tipo   string    `json:"tipo"`
	Texto  string    `json:"texto"`
	ID     int64     `json:"id,omitempty"`
	Pedido int64     `json:"pedido,omitempty"`
	Email  string    `json:"email,omitempty"`
}

func (a *App) agenda(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	de, e1 := time.ParseInLocation(formatoDia, r.URL.Query().Get("de"), a.fuso)
	ate, e2 := time.ParseInLocation(formatoDia, r.URL.Query().Get("ate"), a.fuso)
	if e1 != nil || e2 != nil || ate.Before(de) || ate.Sub(de) > 45*24*time.Hour {
		return nil, falha(400, "periodo", "O período da agenda não é válido. Volte para hoje e tente de novo.")
	}
	sala, _ := strconv.Atoi(r.URL.Query().Get("sala"))
	if err := a.expirarPedidos(ctx); err != nil {
		return nil, err
	}
	admin := a.admin(r) != nil
	fim := ate.AddDate(0, 0, 1)
	blocos := []Bloco{}

	linhas, err := a.DB.QueryContext(ctx, `SELECT o.id, p.id, o.sala_id, o.inicio, o.fim, p.nome, p.email, p.status = 'pendente' FROM ocorrencias o JOIN pedidos p ON p.id = o.pedido_id
		WHERE o.ativa AND o.inicio < $2 AND o.fim > $1 AND ($3 = 0 OR o.sala_id = $3) ORDER BY o.inicio`, de, fim, sala)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	for linhas.Next() {
		var b Bloco
		var pendente bool
		if err := linhas.Scan(&b.ID, &b.Pedido, &b.Sala, &b.Inicio, &b.Fim, &b.Texto, &b.Email, &pendente); err != nil {
			return nil, err
		}
		b.Inicio, b.Fim, b.Tipo = b.Inicio.In(a.fuso), b.Fim.In(a.fuso), "ocupado"
		if !admin {
			b.ID, b.Pedido, b.Texto, b.Email = 0, 0, "Ocupado", ""
		} else if pendente {
			b.Tipo = "pendente"
		}
		blocos = append(blocos, b)
	}
	if err := linhas.Err(); err != nil {
		return nil, err
	}

	fixos, err := a.DB.QueryContext(ctx, `SELECT sala_id, dia_semana, inicio, fim, motivo FROM bloqueios_fixos WHERE $1 = 0 OR sala_id = $1`, sala)
	if err != nil {
		return nil, err
	}
	defer fixos.Close()
	for fixos.Next() {
		var s, dia, i, f int
		var motivo string
		if err := fixos.Scan(&s, &dia, &i, &f, &motivo); err != nil {
			return nil, err
		}
		for d := de; d.Before(fim); d = d.AddDate(0, 0, 1) {
			if int(d.Weekday()) == dia {
				blocos = append(blocos, Bloco{Sala: s, Inicio: d.Add(time.Duration(i) * time.Minute), Fim: d.Add(time.Duration(f) * time.Minute), Tipo: "culto", Texto: motivo})
			}
		}
	}
	if err := fixos.Err(); err != nil {
		return nil, err
	}

	fila, err := a.DB.QueryContext(ctx, `SELECT sala_id, inicio, fim FROM fila WHERE estado = 'vez' AND vez_ate > clock_timestamp() AND visto_em > clock_timestamp() - $4 * interval '1 second'
		AND inicio < $2 AND fim > $1 AND ($3 = 0 OR sala_id = $3)`, de, fim, sala, semSinal.Seconds())
	if err != nil {
		return nil, err
	}
	defer fila.Close()
	for fila.Next() {
		b := Bloco{Tipo: "em_andamento", Texto: "Sendo agendado"}
		if err := fila.Scan(&b.Sala, &b.Inicio, &b.Fim); err != nil {
			return nil, err
		}
		b.Inicio, b.Fim = b.Inicio.In(a.fuso), b.Fim.In(a.fuso)
		blocos = append(blocos, b)
	}
	return map[string]any{"blocos": blocos}, fila.Err()
}

func (a *App) erroDaTela(w http.ResponseWriter, r *http.Request) (any, error) {
	if !a.limite.permitir("erro:"+a.ip(r), 20, time.Minute) {
		return nil, nil
	}
	var d struct {
		Tela    string `json:"tela"`
		Detalhe string `json:"detalhe"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	cod := codigoCurto()
	a.log.Registrar("ERRO", cod, "tela "+cortar(strings.ReplaceAll(d.Tela, "|", " "), 80), cortar(d.Detalhe, 1500))
	return map[string]string{"codigo": cod}, nil
}
