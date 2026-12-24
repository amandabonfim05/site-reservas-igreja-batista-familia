package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Ocorrencia struct {
	ID     int64     `json:"id"`
	Sala   string    `json:"sala"`
	SalaID int       `json:"sala_id"`
	Inicio time.Time `json:"inicio"`
	Fim    time.Time `json:"fim"`
	Ativa  bool      `json:"ativa"`
}

type Pedido struct {
	ID          int64        `json:"-"`
	Codigo      string       `json:"codigo"`
	Token       string       `json:"-"`
	Nome        string       `json:"nome"`
	Email       string       `json:"-"`
	Recorrente  bool         `json:"recorrente"`
	Status      string       `json:"status"`
	ExpiraEm    *time.Time   `json:"expira_em,omitempty"`
	Motivo      string       `json:"motivo,omitempty"`
	CriadoEm    time.Time    `json:"criado_em"`
	Ocorrencias []Ocorrencia `json:"ocorrencias"`
}

func (p Pedido) ativas() (l []Ocorrencia) {
	for _, o := range p.Ocorrencias {
		if o.Ativa {
			l = append(l, o)
		}
	}
	return
}

func (a *App) pedido(ctx context.Context, q consulta, campo string, valor any) (p Pedido, err error) {
	if campo != "id" && campo != "codigo" && campo != "token" {
		return p, fmt.Errorf("campo inválido: %s", campo)
	}
	err = q.QueryRowContext(ctx, `SELECT id, codigo, token, nome, email, recorrente, status, expira_em, motivo, criado_em FROM pedidos WHERE `+campo+` = $1`, valor).
		Scan(&p.ID, &p.Codigo, &p.Token, &p.Nome, &p.Email, &p.Recorrente, &p.Status, &p.ExpiraEm, &p.Motivo, &p.CriadoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return p, falha(404, "reserva", "Não encontramos esta reserva. Confira se o link está completo.")
	}
	if err != nil {
		return p, err
	}
	p.CriadoEm, p.ExpiraEm = p.CriadoEm.In(a.fuso), a.local(p.ExpiraEm)
	linhas, err := q.QueryContext(ctx, `SELECT o.id, o.inicio, o.fim, o.ativa, s.id, s.predio, s.nome FROM ocorrencias o JOIN salas s ON s.id = o.sala_id WHERE o.pedido_id = $1 ORDER BY o.inicio`, p.ID)
	if err != nil {
		return p, err
	}
	defer linhas.Close()
	p.Ocorrencias = []Ocorrencia{}
	for linhas.Next() {
		var o Ocorrencia
		var s Sala
		if err := linhas.Scan(&o.ID, &o.Inicio, &o.Fim, &o.Ativa, &s.ID, &s.Predio, &s.Nome); err != nil {
			return p, err
		}
		o.Inicio, o.Fim = o.Inicio.In(a.fuso), o.Fim.In(a.fuso)
		o.Sala, o.SalaID = s.Completo(), s.ID
		p.Ocorrencias = append(p.Ocorrencias, o)
	}
	return p, linhas.Err()
}

type horario struct{ ini, fim time.Time }

func (a *App) repetir(ini, fim time.Time, ate string) ([]horario, error) {
	ultimo, err := time.ParseInLocation(formatoDia, ate, a.fuso)
	if err != nil {
		return nil, falha(400, "recorrencia", "Escolha até quando a reserva vai se repetir.")
	}
	dia := time.Date(ini.Year(), ini.Month(), ini.Day(), 0, 0, 0, 0, a.fuso)
	if ultimo.After(dia.AddDate(0, mesesRecorrente, 0)) {
		return nil, falha(400, "recorrencia", fmt.Sprintf("A repetição pode durar no máximo %d meses a partir da primeira data.", mesesRecorrente))
	}
	var l []horario
	for d := 0; !dia.AddDate(0, 0, d).After(ultimo); d += 7 {
		l = append(l, horario{ini.AddDate(0, 0, d), fim.AddDate(0, 0, d)})
	}
	if len(l) < 2 {
		return nil, falha(400, "recorrencia", "Para repetir toda semana, a data final precisa ser pelo menos uma semana depois da primeira.")
	}
	return l, nil
}

func (a *App) reservar(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Fila     string `json:"fila"`
		Nome     string `json:"nome"`
		Email    string `json:"email"`
		Ate      string `json:"ate"`
		SoLivres bool   `json:"so_livres"`
		Forcar   bool   `json:"forcar"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	nome, email, err := lerPessoa(d.Nome, d.Email)
	if err != nil {
		return nil, err
	}
	if err := a.expirarPedidos(r.Context()); err != nil {
		return nil, err
	}
	admin := a.admin(r) != nil
	var p Pedido
	err = a.tx(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		var filaID int64
		var sala int
		var ini, fim time.Time
		err := tx.QueryRowContext(ctx, `SELECT id, sala_id, inicio, fim FROM fila WHERE token = $1`, d.Fila).Scan(&filaID, &sala, &ini, &fim)
		if errors.Is(err, sql.ErrNoRows) {
			return falha(409, "fila", "Escolha a sala e o horário de novo antes de salvar.")
		}
		if err != nil {
			return err
		}
		ini, fim = ini.In(a.fuso), fim.In(a.fuso)
		if err := travarSala(ctx, tx, sala); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fila SET visto_em = clock_timestamp() WHERE id = $1 AND visto_em > clock_timestamp() - $2 * interval '1 second'`, filaID, semSinal.Seconds()); err != nil {
			return err
		}
		if err := a.avancarFila(ctx, tx, sala); err != nil {
			return err
		}
		l, err := a.lugar(ctx, tx, d.Fila)
		if err != nil {
			return err
		}
		if l.Estado == "concluida" {
			return falha(409, "fila", "Esta reserva já foi salva. Confira seu e-mail ou a agenda.")
		}
		if l.Estado != "vez" {
			return falha(409, "fila_"+l.Estado, l.Mensagem)
		}
		s, err := a.validar(ctx, tx, sala, ini, fim, admin, d.Forcar)
		if err != nil {
			return err
		}
		datas := []horario{{ini, fim}}
		if d.Ate != "" {
			if datas, err = a.repetir(ini, fim, d.Ate); err != nil {
				return err
			}
			livres, ocupadas, err := a.separarLivres(ctx, tx, sala, filaID, datas)
			if err != nil {
				return err
			}
			if len(ocupadas) > 0 && !d.SoLivres {
				f := falha(409, "datas_ocupadas", fmt.Sprintf("%d das %d datas já estão ocupadas. Você pode pedir só as datas livres.", len(ocupadas), len(datas)))
				if len(livres) == 0 {
					f = falha(409, "ocupado", "Todas as datas já estão ocupadas. Escolha outro horário ou outra sala.")
				}
				dias := []string{}
				for _, o := range ocupadas {
					dias = append(dias, o.ini.Format("02/01/2006"))
				}
				f.Dados = map[string]any{"ocupadas": dias, "livres": len(livres)}
				return f
			}
			datas = livres
		}
		if len(datas) == 0 {
			return falha(409, "ocupado", "Todas as datas já estão ocupadas. Escolha outro horário ou outra sala.")
		}
		c, err := a.config(ctx, tx)
		if err != nil {
			return err
		}
		status, expira := "confirmado", (*time.Time)(nil)
		tarde := minuto(fim) > c.Limite || minuto(fim) == 0
		if d.Ate != "" || (tarde && !admin) {
			prazo := prazoRecorrente
			if tarde {
				prazo = prazoForaDoHorio
			}
			e := a.agora().Add(prazo)
			if datas[0].ini.Before(e) {
				e = datas[0].ini
			}
			status, expira = "pendente", &e
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO pedidos (codigo, token, nome, email, recorrente, status, expira_em) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			codigoDe(10), aleatorio(20), nome, email, d.Ate != "", status, expira).Scan(&id); err != nil {
			return err
		}
		for _, h := range datas {
			if _, err := tx.ExecContext(ctx, `INSERT INTO ocorrencias (pedido_id, sala_id, inicio, fim) VALUES ($1, $2, $3, $4)`, id, s.ID, h.ini, h.fim); err != nil {
				if sobreposicao(err) {
					return falha(409, "ocupado", "Este horário acabou de ser reservado por outra pessoa. Escolha outro horário ou outra sala.")
				}
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fila SET estado = 'concluida' WHERE id = $1`, filaID); err != nil {
			return err
		}
		if err := a.avancarFila(ctx, tx, sala); err != nil {
			return err
		}
		p, err = a.pedido(ctx, tx, "id", id)
		return err
	})
	if err != nil {
		return nil, err
	}
	msg := "Sala reservada! Enviamos o comprovante para " + p.Email + "."
	if !a.Email.Ativo() {
		msg = "Sala reservada! Guarde o comprovante e o link para cancelar."
	}
	if p.Status == "pendente" {
		msg = "Pedido enviado! O horário fica guardado até a igreja responder, no máximo até " + p.ExpiraEm.In(a.fuso).Format("02/01 às 15:04") + "."
		if admin {
			msg += " Aprove em Administração, na parte “Pedidos para aprovar”."
		}
		a.avisarPedido(p, "recebido", "")
		a.avisarAdmins(p)
	} else {
		a.avisarPedido(p, "confirmado", "")
	}
	return map[string]any{"mensagem": msg, "token": p.Token, "reserva": p}, nil
}

func (a *App) separarLivres(ctx context.Context, tx *sql.Tx, sala int, filaID int64, datas []horario) (livres, ocupadas []horario, err error) {
	for _, h := range datas {
		var ocupada bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ocorrencias WHERE ativa AND sala_id = $1 AND inicio < $3 AND fim > $2)
			OR EXISTS (SELECT 1 FROM fila WHERE estado = 'vez' AND id <> $4 AND sala_id = $1 AND inicio < $3 AND fim > $2)`, sala, h.ini, h.fim, filaID).Scan(&ocupada); err != nil {
			return
		}
		if ocupada {
			ocupadas = append(ocupadas, h)
		} else {
			livres = append(livres, h)
		}
	}
	return
}

func (a *App) expirarPedidos(ctx context.Context) error {
	var ids []int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		linhas, err := tx.QueryContext(ctx, `UPDATE pedidos SET status = 'expirado' WHERE status = 'pendente' AND expira_em <= now() RETURNING id`)
		if err != nil {
			return err
		}
		for linhas.Next() {
			var id int64
			if err := linhas.Scan(&id); err != nil {
				linhas.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := linhas.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE ocorrencias SET ativa = false WHERE pedido_id = $1`, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		p, err := a.pedido(ctx, a.DB, "id", id)
		if err != nil {
			return err
		}
		a.avisarPedido(p, "expirado", "")
	}
	return nil
}

func (a *App) cancelar(ctx context.Context, pedidoID, ocorrencia int64) (Pedido, []Ocorrencia, error) {
	var p Pedido
	var canceladas []Ocorrencia
	err := a.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM pedidos WHERE id = $1 FOR UPDATE`, pedidoID); err != nil {
			return err
		}
		linhas, err := tx.QueryContext(ctx, `UPDATE ocorrencias SET ativa = false WHERE pedido_id = $1 AND ativa AND inicio > now() AND ($2 = 0 OR id = $2) RETURNING id`, pedidoID, ocorrencia)
		if err != nil {
			return err
		}
		ids := map[int64]bool{}
		for linhas.Next() {
			var id int64
			if err := linhas.Scan(&id); err != nil {
				linhas.Close()
				return err
			}
			ids[id] = true
		}
		if err := linhas.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return falha(409, "cancelamento", "Não há o que cancelar: esta reserva já começou ou já foi cancelada.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE pedidos SET status = 'cancelado' WHERE id = $1 AND status IN ('confirmado', 'pendente') AND NOT EXISTS (SELECT 1 FROM ocorrencias WHERE pedido_id = $1 AND ativa)`, pedidoID); err != nil {
			return err
		}
		p, err = a.pedido(ctx, tx, "id", pedidoID)
		for _, o := range p.Ocorrencias {
			if ids[o.ID] {
				canceladas = append(canceladas, o)
			}
		}
		return err
	})
	return p, canceladas, err
}

func (a *App) verComprovante(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.pedido(r.Context(), a.DB, "codigo", strings.ToUpper(r.PathValue("codigo")))
}

func (a *App) minhaReserva(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.pedido(r.Context(), a.DB, "token", r.PathValue("token"))
}

func (a *App) cancelarMinha(w http.ResponseWriter, r *http.Request) (any, error) {
	var d struct {
		Ocorrencia int64 `json:"ocorrencia"`
	}
	if err := ler(r, &d); err != nil {
		return nil, err
	}
	p, err := a.pedido(r.Context(), a.DB, "token", r.PathValue("token"))
	if err != nil {
		return nil, err
	}
	p, canceladas, err := a.cancelar(r.Context(), p.ID, d.Ocorrencia)
	if err != nil {
		return nil, err
	}
	a.avisarPedido(p, "cancelado", a.datasTexto(canceladas))
	return p, nil
}
