package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func idDe(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func (a *App) pendentes(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := a.expirarPedidos(r.Context()); err != nil {
		return nil, err
	}
	linhas, err := a.DB.QueryContext(r.Context(), `SELECT id FROM pedidos WHERE status = 'pendente' ORDER BY expira_em`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for linhas.Next() {
		var id int64
		if err := linhas.Scan(&id); err != nil {
			linhas.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := linhas.Err(); err != nil {
		return nil, err
	}
	lista := []map[string]any{}
	for _, id := range ids {
		p, err := a.pedido(r.Context(), a.DB, "id", id)
		if err != nil {
			return nil, err
		}
		lista = append(lista, map[string]any{"id": p.ID, "nome": p.Nome, "email": p.Email, "recorrente": p.Recorrente, "expira_em": p.ExpiraEm, "ocorrencias": p.ativas()})
	}
	return lista, nil
}

func (a *App) responderPedido(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Aprovar bool   `json:"aprovar"`
		Motivo  string `json:"motivo"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	d.Motivo = cortar(strings.TrimSpace(d.Motivo), 300)
	if err := a.expirarPedidos(r.Context()); err != nil {
		return nil, err
	}
	novo, evento := "recusado", "recusado"
	if d.Aprovar {
		novo, evento = "confirmado", "aprovado"
	}
	var p Pedido
	err := a.tx(r.Context(), func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `UPDATE pedidos SET status = $2, motivo = $3, expira_em = NULL WHERE id = $1 AND status = 'pendente' AND expira_em > now()`, idDe(r), novo, d.Motivo)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return falha(409, "pedido", "Este pedido já foi respondido, cancelado ou venceu. Atualize a lista.")
		}
		if p, err = a.pedido(r.Context(), tx, "id", idDe(r)); err != nil {
			return err
		}
		if !d.Aprovar {
			_, err = tx.ExecContext(r.Context(), `UPDATE ocorrencias SET ativa = false WHERE pedido_id = $1`, p.ID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	a.avisarPedido(p, evento, d.Motivo)
	return nil, nil
}

func (a *App) alterarOcorrencia(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Sala   int    `json:"sala"`
		Inicio string `json:"inicio"`
		Fim    string `json:"fim"`
		Forcar bool   `json:"forcar"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	ini, fim, err := a.lerHorario(d.Inicio, d.Fim)
	if err != nil {
		return nil, err
	}
	var p Pedido
	var antes string
	err = a.tx(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if _, err := a.validar(ctx, tx, d.Sala, ini, fim, true, d.Forcar); err != nil {
			return err
		}
		if err := travarSala(ctx, tx, d.Sala); err != nil {
			return err
		}
		var pedido int64
		var s Sala
		var i0, f0 time.Time
		err := tx.QueryRowContext(ctx, `SELECT s.predio, s.nome, o.inicio, o.fim FROM ocorrencias o JOIN salas s ON s.id = o.sala_id WHERE o.id = $1 FOR UPDATE OF o`, idDe(r)).Scan(&s.Predio, &s.Nome, &i0, &f0)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		antes = a.datasTexto([]Ocorrencia{{Sala: s.Completo(), Inicio: i0, Fim: f0}})
		err = tx.QueryRowContext(ctx, `UPDATE ocorrencias SET sala_id = $2, inicio = $3, fim = $4 WHERE id = $1 AND ativa RETURNING pedido_id`, idDe(r), d.Sala, ini, fim).Scan(&pedido)
		if errors.Is(err, sql.ErrNoRows) {
			return falha(409, "reserva", "Esta reserva não existe mais. Atualize a agenda.")
		}
		if sobreposicao(err) {
			return falha(409, "ocupado", "Já existe uma reserva nesse horário. Escolha outro horário ou outra sala.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pedidos SET expira_em = LEAST(expira_em, (SELECT min(inicio) FROM ocorrencias WHERE pedido_id = $1 AND ativa)) WHERE id = $1 AND status = 'pendente'`, pedido); err != nil {
			return err
		}
		p, err = a.pedido(ctx, tx, "id", pedido)
		return err
	})
	if err != nil {
		return nil, err
	}
	return a.avisarAgora(p, "alterado", antes), nil
}

func (a *App) cancelarOcorrencia(w http.ResponseWriter, r *http.Request) (any, error) {
	var pedido int64
	err := a.DB.QueryRowContext(r.Context(), `SELECT pedido_id FROM ocorrencias WHERE id = $1`, idDe(r)).Scan(&pedido)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, falha(404, "reserva", "Esta reserva não existe mais. Atualize a agenda.")
	}
	if err != nil {
		return nil, err
	}
	id := idDe(r)
	if r.URL.Query().Get("todas") == "1" {
		id = 0
	}
	p, canceladas, err := a.cancelar(r.Context(), pedido, id)
	if err != nil {
		return nil, err
	}
	return a.avisarAgora(p, "cancelado_igreja", a.datasTexto(canceladas)), nil
}

func (a *App) futuras(ctx context.Context, salas string, args ...any) ([]string, error) {
	linhas, err := a.DB.QueryContext(ctx, `SELECT s.predio, s.nome, p.nome, o.inicio, o.fim FROM ocorrencias o JOIN pedidos p ON p.id = o.pedido_id JOIN salas s ON s.id = o.sala_id
		WHERE o.ativa AND o.fim > now() AND `+salas+` ORDER BY o.inicio LIMIT 50`, args...)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	l := []string{}
	for linhas.Next() {
		var s Sala
		var nome string
		var i, f time.Time
		if err := linhas.Scan(&s.Predio, &s.Nome, &nome, &i, &f); err != nil {
			return nil, err
		}
		l = append(l, s.Completo()+", "+a.extenso(i, f)+" ("+nome+")")
	}
	return l, linhas.Err()
}

func (a *App) alterarSala(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Nome      string `json:"nome"`
		Liberada  bool   `json:"liberada"`
		Confirmar bool   `json:"confirmar"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	d.Nome = strings.Join(strings.Fields(d.Nome), " ")
	if n := len([]rune(d.Nome)); n < 1 || n > 50 {
		return nil, falha(400, "nome", "O nome da sala precisa ter de 1 a 50 letras.")
	}
	s, err := a.sala(r.Context(), a.DB, int(idDe(r)))
	if err != nil {
		return nil, err
	}
	if s.Liberada && !d.Liberada && !d.Confirmar {
		l, err := a.futuras(r.Context(), `o.sala_id = $1`, s.ID)
		if err != nil {
			return nil, err
		}
		if len(l) > 0 {
			f := falha(409, "confirmar", "Esta sala tem reservas futuras. Elas continuam valendo se você bloquear; cancele pela Agenda as que não puderem acontecer.")
			f.Dados = l
			return nil, f
		}
	}
	_, err = a.DB.ExecContext(r.Context(), `UPDATE salas SET nome = $2, liberada = $3 WHERE id = $1`, s.ID, d.Nome, d.Liberada)
	return nil, err
}

func (a *App) liberarPredio(w http.ResponseWriter, r *http.Request) (any, error) {
	_, err := a.DB.ExecContext(r.Context(), `UPDATE salas SET liberada = true WHERE predio = $1`, r.PathValue("predio"))
	return nil, err
}

func (a *App) criarAviso(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Titulo, Texto, Ate string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	d.Titulo, d.Texto = strings.TrimSpace(d.Titulo), strings.TrimSpace(d.Texto)
	if d.Titulo == "" || d.Texto == "" || len([]rune(d.Titulo)) > 80 || len([]rune(d.Texto)) > 600 {
		return nil, falha(400, "aviso", "Escreva um título (até 80 letras) e um texto (até 600 letras).")
	}
	var ate any
	if d.Ate != "" {
		if _, err := time.Parse(formatoDia, d.Ate); err != nil {
			return nil, falha(400, "aviso", "A data final do aviso não é válida.")
		}
		ate = d.Ate
	}
	_, err := a.DB.ExecContext(r.Context(), `INSERT INTO avisos (titulo, texto, ate) VALUES ($1, $2, $3)`, d.Titulo, d.Texto, ate)
	return nil, err
}

func (a *App) apagarAviso(w http.ResponseWriter, r *http.Request) (any, error) {
	_, err := a.DB.ExecContext(r.Context(), `DELETE FROM avisos WHERE id = $1`, idDe(r))
	return nil, err
}

func (a *App) alterarConfig(w http.ResponseWriter, r *http.Request) (any, error) {
	var c Config
	if err := ler(r, &c); err != nil {
		return nil, err
	}
	if c.Abre < 0 || c.Fecha > 1440 || c.Abre >= c.Fecha || c.Abre%30 != 0 || c.Fecha%30 != 0 || c.Limite%30 != 0 || c.Limite < c.Abre || c.Limite > c.Fecha {
		return nil, falha(400, "horario", "Confira os horários: a abertura vem antes do fechamento, e o limite sem aprovação fica entre os dois.")
	}
	_, err := a.DB.ExecContext(r.Context(), `UPDATE config SET abre = $1, fecha = $2, limite_sem_aprovacao = $3`, c.Abre, c.Fecha, c.Limite)
	return nil, err
}

func (a *App) listarBloqueios(w http.ResponseWriter, r *http.Request) (any, error) {
	linhas, err := a.DB.QueryContext(r.Context(), `SELECT b.id, s.predio, s.nome, b.dia_semana, b.inicio, b.fim, b.motivo FROM bloqueios_fixos b JOIN salas s ON s.id = b.sala_id ORDER BY s.ordem, b.dia_semana, b.inicio`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	l := []map[string]any{}
	for linhas.Next() {
		var id, dia, i, f int
		var s Sala
		var motivo string
		if err := linhas.Scan(&id, &s.Predio, &s.Nome, &dia, &i, &f, &motivo); err != nil {
			return nil, err
		}
		l = append(l, map[string]any{"id": id, "sala": s.Completo(), "dia": dia, "inicio": i, "fim": f, "motivo": motivo})
	}
	return l, linhas.Err()
}

func (a *App) criarBloqueio(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Sala, Dia, Inicio, Fim int
		Motivo                 string
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	d.Motivo = strings.TrimSpace(d.Motivo)
	if _, err := a.sala(r.Context(), a.DB, d.Sala); err != nil {
		return nil, err
	}
	if d.Dia < 0 || d.Dia > 6 || d.Inicio < 0 || d.Fim > 1440 || d.Inicio >= d.Fim || d.Inicio%30 != 0 || d.Fim%30 != 0 || d.Motivo == "" || len([]rune(d.Motivo)) > 80 {
		return nil, falha(400, "bloqueio", "Informe o motivo e um horário em que o fim venha depois do início.")
	}
	_, err := a.DB.ExecContext(r.Context(), `INSERT INTO bloqueios_fixos (sala_id, dia_semana, inicio, fim, motivo) VALUES ($1, $2, $3, $4, $5)`, d.Sala, d.Dia, d.Inicio, d.Fim, d.Motivo)
	return nil, err
}

func (a *App) apagarBloqueio(w http.ResponseWriter, r *http.Request) (any, error) {
	_, err := a.DB.ExecContext(r.Context(), `DELETE FROM bloqueios_fixos WHERE id = $1`, idDe(r))
	return nil, err
}

func (a *App) pessoas(w http.ResponseWriter, r *http.Request) (any, error) {
	agora := a.agora()
	mes := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, a.fuso)
	linhas, err := a.DB.QueryContext(r.Context(), `SELECT p.email, (array_agg(p.nome ORDER BY p.id DESC))[1], count(o.id),
		max(o.inicio) FILTER (WHERE o.inicio <= now()), min(o.inicio) FILTER (WHERE o.inicio > now()),
		bool_or(p.recorrente AND o.inicio > now()), min(p.criado_em) >= $1, COALESCE(max(b.observacoes), '')
		FROM pedidos p JOIN ocorrencias o ON o.pedido_id = p.id AND o.ativa LEFT JOIN pessoas_obs b ON b.email = p.email
		GROUP BY p.email ORDER BY 2`, mes)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	type pessoa struct {
		Nome        string     `json:"nome"`
		Email       string     `json:"email"`
		Reservas    int        `json:"reservas"`
		Ultima      *time.Time `json:"ultima"`
		Proxima     *time.Time `json:"proxima"`
		Recorrente  bool       `json:"recorrente"`
		Nova        bool       `json:"nova"`
		Observacoes string     `json:"observacoes"`
	}
	l := []pessoa{}
	for linhas.Next() {
		var p pessoa
		if err := linhas.Scan(&p.Email, &p.Nome, &p.Reservas, &p.Ultima, &p.Proxima, &p.Recorrente, &p.Nova, &p.Observacoes); err != nil {
			return nil, err
		}
		p.Ultima, p.Proxima = a.local(p.Ultima), a.local(p.Proxima)
		l = append(l, p)
	}
	return l, linhas.Err()
}

func (a *App) observar(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct{ Email, Observacoes string }
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	d.Observacoes = strings.TrimSpace(d.Observacoes)
	if len([]rune(d.Observacoes)) > 500 {
		return nil, falha(400, "observacoes", "A observação pode ter até 500 letras.")
	}
	_, err := a.DB.ExecContext(r.Context(), `INSERT INTO pessoas_obs VALUES ($1, $2) ON CONFLICT (email) DO UPDATE SET observacoes = $2`, strings.ToLower(d.Email), d.Observacoes)
	return nil, err
}

type envio struct {
	De    string `json:"de"`
	Ate   string `json:"ate"`
	Salas []int  `json:"salas"`
	Nomes bool   `json:"nomes"`
	Email string `json:"email"`
}

func (a *App) textoAgenda(ctx context.Context, e envio) (string, error) {
	de, e1 := time.ParseInLocation(formatoDia, e.De, a.fuso)
	ate, e2 := time.ParseInLocation(formatoDia, e.Ate, a.fuso)
	if e1 != nil || e2 != nil || ate.Before(de) || ate.Sub(de) > 190*24*time.Hour {
		return "", falha(400, "periodo", "Escolha um período válido, de até 6 meses.")
	}
	salas, err := a.salas(ctx, a.DB)
	if err != nil {
		return "", err
	}
	quer := map[int]bool{}
	for _, id := range e.Salas {
		quer[id] = true
	}
	var s strings.Builder
	fmt.Fprintf(&s, "Reservas da Igreja Batista da Família\n%s a %s\n", de.Format("02/01/2006"), ate.Format("02/01/2006"))
	total := 0
	for _, sala := range salas {
		if len(quer) > 0 && !quer[sala.ID] {
			continue
		}
		linhas, err := a.DB.QueryContext(ctx, `SELECT o.inicio, o.fim, p.nome, p.status = 'pendente' FROM ocorrencias o JOIN pedidos p ON p.id = o.pedido_id WHERE o.ativa AND o.sala_id = $1 AND o.inicio >= $2 AND o.inicio < $3 ORDER BY o.inicio`, sala.ID, de, ate.AddDate(0, 0, 1))
		if err != nil {
			return "", err
		}
		n := 0
		for linhas.Next() {
			var i, f time.Time
			var nome string
			var pendente bool
			if err := linhas.Scan(&i, &f, &nome, &pendente); err != nil {
				linhas.Close()
				return "", err
			}
			if n == 0 {
				s.WriteString("\n*" + sala.Completo() + "*\n")
			}
			n++
			i, f = i.In(a.fuso), f.In(a.fuso)
			fmt.Fprintf(&s, "%s (%s) %s às %s", i.Format("02/01"), strings.TrimSuffix(diasSemana[i.Weekday()], "-feira"), i.Format("15:04"), f.Format("15:04"))
			if e.Nomes {
				s.WriteString(" - " + nome)
			}
			if pendente {
				s.WriteString(" (aguardando aprovação)")
			}
			s.WriteString("\n")
		}
		if err := linhas.Err(); err != nil {
			return "", err
		}
		if n == 0 && len(quer) > 0 {
			s.WriteString("\n*" + sala.Completo() + "*\nSem reservas no período\n")
		}
		total += n
	}
	if total == 0 && len(quer) == 0 {
		s.WriteString("\nNenhuma reserva no período.\n")
	}
	return s.String(), nil
}

func (a *App) enviarAgenda(w http.ResponseWriter, r *http.Request) (any, error) {
	var d envio
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	t, err := a.textoAgenda(r.Context(), d)
	if err != nil {
		return nil, err
	}
	if d.Email == "" {
		return map[string]string{"texto": t}, nil
	}
	email := strings.ToLower(strings.TrimSpace(d.Email))
	if err := validarEmail(email); err != nil {
		return nil, err
	}
	if !a.Email.Ativo() {
		return nil, falha(409, "email_desligado", "O envio de e-mails ainda não foi configurado no servidor.")
	}
	if err := a.Email.mandar(email, "Agenda de reservas", strings.ReplaceAll(t, "*", "")); err != nil {
		return nil, fmt.Errorf("envio da agenda: %w", err)
	}
	return map[string]string{"mensagem": "Agenda enviada para " + email + "."}, nil
}

func (a *App) listarErros(w http.ResponseWriter, r *http.Request) (any, error) {
	linhas, err := a.DB.QueryContext(r.Context(), `SELECT quando, nivel, codigo, onde, detalhe FROM erros ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	l := []map[string]any{}
	for linhas.Next() {
		var q time.Time
		var nivel, codigo, onde, detalhe string
		if err := linhas.Scan(&q, &nivel, &codigo, &onde, &detalhe); err != nil {
			return nil, err
		}
		l = append(l, map[string]any{"quando": q, "nivel": nivel, "codigo": codigo, "onde": onde, "detalhe": detalhe})
	}
	return l, linhas.Err()
}
