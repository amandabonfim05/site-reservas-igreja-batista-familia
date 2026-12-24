package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

const semSinal = 20 * time.Second

const maxFilaPorIP = 15

type LugarNaFila struct {
	Token    string `json:"token"`
	Estado   string `json:"estado"`
	Posicao  int    `json:"posicao"`
	Restante int    `json:"restante"`
	Espera   int    `json:"espera"`
	Mensagem string `json:"mensagem"`
}

func travarSala(ctx context.Context, tx *sql.Tx, sala int) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(77, $1)`, sala)
	return err
}

func (a *App) avancarFila(ctx context.Context, tx *sql.Tx, sala int) error {
	for _, q := range []string{
		`UPDATE fila SET estado = 'expirada' WHERE sala_id = $1 AND estado = 'vez' AND (vez_ate <= clock_timestamp() OR visto_em < clock_timestamp() - $2 * interval '1 second')`,
		`UPDATE fila SET estado = 'saiu' WHERE sala_id = $1 AND estado = 'aguardando' AND visto_em < clock_timestamp() - $2 * interval '1 second'`,
	} {
		if _, err := tx.ExecContext(ctx, q, sala, semSinal.Seconds()); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE fila f SET estado = 'ocupado' WHERE sala_id = $1 AND estado IN ('aguardando', 'vez')
		AND EXISTS (SELECT 1 FROM ocorrencias o WHERE o.ativa AND o.sala_id = f.sala_id AND o.inicio < f.fim AND o.fim > f.inicio)`, sala); err != nil {
		return err
	}
	linhas, err := tx.QueryContext(ctx, `SELECT id FROM fila WHERE sala_id = $1 AND estado = 'aguardando' ORDER BY id`, sala)
	if err != nil {
		return err
	}
	var ids []int64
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
		if _, err := tx.ExecContext(ctx, `UPDATE fila f SET estado = 'vez', vez_ate = clock_timestamp() + $2 * interval '1 second' WHERE id = $1 AND NOT EXISTS (
			SELECT 1 FROM fila o WHERE o.sala_id = f.sala_id AND o.inicio < f.fim AND o.fim > f.inicio
			AND (o.estado = 'vez' OR (o.estado = 'aguardando' AND o.id < f.id)))`, id, a.TempoVez.Seconds()); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) lugar(ctx context.Context, q consulta, token string) (l LugarNaFila, err error) {
	var id int64
	var restante float64
	var ocupandoResta sql.NullFloat64
	var aFrente int
	err = q.QueryRowContext(ctx, `SELECT f.id, f.estado, GREATEST(0, COALESCE(EXTRACT(EPOCH FROM f.vez_ate - clock_timestamp()), 0)),
		(SELECT count(*) FROM fila o WHERE o.sala_id = f.sala_id AND o.inicio < f.fim AND o.fim > f.inicio AND o.id <> f.id AND (o.estado = 'vez' OR (o.estado = 'aguardando' AND o.id < f.id))),
		(SELECT max(EXTRACT(EPOCH FROM o.vez_ate - clock_timestamp())) FROM fila o WHERE o.sala_id = f.sala_id AND o.inicio < f.fim AND o.fim > f.inicio AND o.id <> f.id AND o.estado = 'vez')
		FROM fila f WHERE f.token = $1`, token).Scan(&id, &l.Estado, &restante, &aFrente, &ocupandoResta)
	if errors.Is(err, sql.ErrNoRows) {
		return l, falha(404, "fila", "Seu lugar na fila não foi encontrado. Escolha o horário de novo.")
	}
	if err != nil {
		return l, err
	}
	l.Token = token
	switch l.Estado {
	case "vez":
		l.Posicao, l.Restante = 1, int(restante)
		l.Mensagem = "É a sua vez! Conclua a reserva antes de o tempo acabar."
	case "aguardando":
		l.Posicao = aFrente + 1
		espera := max(0, ocupandoResta.Float64)
		if ocupandoResta.Valid {
			espera += float64(aFrente-1) * a.TempoVez.Seconds()
		} else {
			espera = float64(aFrente) * a.TempoVez.Seconds()
		}
		l.Espera = int(espera) + 1
		l.Mensagem = "Este horário está sendo agendado por outra pessoa. Você entrou na fila e será chamado automaticamente."
	case "ocupado":
		l.Mensagem = "Este horário acabou de ser reservado por outra pessoa. Escolha outro horário ou outra sala."
	case "expirada":
		l.Mensagem = "Seu tempo para concluir acabou, e o horário passou para a próxima pessoa. Você pode tentar de novo, no fim da fila."
	case "saiu":
		l.Mensagem = "Você saiu da fila porque a página ficou sem conexão. Escolha o horário de novo."
	}
	return l, nil
}

func (a *App) entrarNaFila(w http.ResponseWriter, r *http.Request) (any, error) {
	var p struct {
		Sala   int    `json:"sala"`
		Inicio string `json:"inicio"`
		Fim    string `json:"fim"`
		Forcar bool   `json:"forcar"`
	}
	if err := ler(r, &p); err != nil {
		return nil, err
	}
	ini, fim, err := a.lerHorario(p.Inicio, p.Fim)
	if err != nil {
		return nil, err
	}
	if err := a.expirarPedidos(r.Context()); err != nil {
		return nil, err
	}
	admin := a.admin(r) != nil
	ip := a.ip(r)
	var l LugarNaFila
	err = a.tx(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if _, err := a.validar(ctx, tx, p.Sala, ini, fim, admin, p.Forcar); err != nil {
			return err
		}
		if err := travarSala(ctx, tx, p.Sala); err != nil {
			return err
		}
		var ocupado bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ocorrencias WHERE ativa AND sala_id = $1 AND inicio < $3 AND fim > $2)`, p.Sala, ini, fim).Scan(&ocupado); err != nil {
			return err
		}
		if ocupado {
			return falha(409, "ocupado", "Esta sala já está reservada em parte desse horário. Escolha outro horário ou outra sala.")
		}
		var abertos int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM fila WHERE ip = $1 AND estado IN ('aguardando', 'vez') AND visto_em > clock_timestamp() - $2 * interval '1 second'`, ip, semSinal.Seconds()).Scan(&abertos); err != nil {
			return err
		}
		if abertos >= maxFilaPorIP {
			return falha(429, "muitos", "Há muitas reservas em andamento nesta mesma rede. Aguarde um minuto e tente de novo.")
		}
		token := aleatorio(16)
		if _, err := tx.ExecContext(ctx, `INSERT INTO fila (token, ip, sala_id, inicio, fim) VALUES ($1, $2, $3, $4, $5)`, token, ip, p.Sala, ini, fim); err != nil {
			return err
		}
		if err := a.avancarFila(ctx, tx, p.Sala); err != nil {
			return err
		}
		l, err = a.lugar(ctx, tx, token)
		return err
	})
	return l, err
}

func (a *App) verFila(w http.ResponseWriter, r *http.Request) (any, error) {
	token := r.PathValue("token")
	var l LugarNaFila
	err := a.tx(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		var sala int
		err := tx.QueryRowContext(ctx, `SELECT sala_id FROM fila WHERE token = $1`, token).Scan(&sala)
		if errors.Is(err, sql.ErrNoRows) {
			return falha(404, "fila", "Seu lugar na fila não foi encontrado. Escolha o horário de novo.")
		}
		if err != nil {
			return err
		}
		if err := travarSala(ctx, tx, sala); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fila SET visto_em = clock_timestamp() WHERE token = $1 AND visto_em > clock_timestamp() - $2 * interval '1 second'`, token, semSinal.Seconds()); err != nil {
			return err
		}
		if err := a.avancarFila(ctx, tx, sala); err != nil {
			return err
		}
		l, err = a.lugar(ctx, tx, token)
		return err
	})
	return l, err
}

func (a *App) sairDaFila(w http.ResponseWriter, r *http.Request) (any, error) {
	return nil, a.tx(r.Context(), func(tx *sql.Tx) error {
		var sala int
		err := tx.QueryRowContext(r.Context(), `SELECT sala_id FROM fila WHERE token = $1`, r.PathValue("token")).Scan(&sala)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := travarSala(r.Context(), tx, sala); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE fila SET estado = 'saiu' WHERE token = $1 AND estado IN ('aguardando', 'vez')`, r.PathValue("token")); err != nil {
			return err
		}
		return a.avancarFila(r.Context(), tx, sala)
	})
}
