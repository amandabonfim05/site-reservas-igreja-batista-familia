package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

type cena struct {
	t   *testing.T
	a   *App
	url string
	log string
}

func nova(t *testing.T, vez time.Duration) *cena {
	t.Helper()
	dsn := os.Getenv("TESTE_DATABASE_URL")
	if dsn == "" {
		t.Skip("defina TESTE_DATABASE_URL com um banco só para testes")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	pasta := t.TempDir()
	a, err := Novo(Opcoes{DB: db, Site: fstest.MapFS{"index.html": {Data: []byte("ok")}}, URL: "http://teste", AdminEmail: "admin@teste.com", PastaLog: pasta, TempoVez: vez})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Migrar(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(a.Rotas())
	t.Cleanup(s.Close)
	return &cena{t, a, s.URL, pasta}
}

type resp struct {
	status int
	m      map[string]any
	bruto  string
}

func (r resp) erro() (tipo, msg string) {
	e, _ := r.m["erro"].(map[string]any)
	tipo, _ = e["tipo"].(string)
	msg, _ = e["mensagem"].(string)
	return
}

func (c *cena) chamar(cl *http.Client, metodo, rota string, corpo any) resp {
	c.t.Helper()
	b, _ := json.Marshal(corpo)
	req, _ := http.NewRequest(metodo, c.url+rota, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if cl == nil {
		cl = http.DefaultClient
	}
	r, err := cl.Do(req)
	if err != nil {
		c.t.Error(err)
		return resp{}
	}
	defer r.Body.Close()
	tudo, _ := io.ReadAll(r.Body)
	x := resp{status: r.StatusCode, bruto: string(tudo)}
	json.Unmarshal(tudo, &x.m)
	return x
}

func (c *cena) admin() *http.Client {
	c.t.Helper()
	link, err := c.a.Convite(context.Background(), "admin@teste.com")
	if err != nil {
		c.t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Jar: jar}
	_, token, _ := strings.Cut(link, "#")
	if r := c.chamar(cl, "POST", "/api/admin/senha", map[string]string{"token": token, "senha": "senha-de-teste"}); r.status != 200 {
		c.t.Fatal(r.bruto)
	}
	return cl
}

func (c *cena) dia(w time.Weekday) string {
	d := c.a.agora().AddDate(0, 0, 10)
	for d.Weekday() != w {
		d = d.AddDate(0, 0, 1)
	}
	return d.Format(formatoDia)
}

func (c *cena) entrar(cl *http.Client, sala int, dia, ini, fim string) resp {
	c.t.Helper()
	return c.chamar(cl, "POST", "/api/fila", map[string]any{"sala": sala, "inicio": dia + "T" + ini, "fim": dia + "T" + fim})
}

func (c *cena) salvar(cl *http.Client, fila resp, extra map[string]any) resp {
	c.t.Helper()
	d := map[string]any{"fila": fila.m["token"], "nome": "Maria da Silva", "email": "maria@teste.com"}
	for k, v := range extra {
		d[k] = v
	}
	return c.chamar(cl, "POST", "/api/reservas", d)
}

func status(r resp) string {
	m, _ := r.m["reserva"].(map[string]any)
	s, _ := m["status"].(string)
	return s
}

func quer(t *testing.T, r resp, st int, tipo string) {
	t.Helper()
	if got, _ := r.erro(); r.status != st || got != tipo {
		t.Fatalf("esperava %d %q, veio %d %s", st, tipo, r.status, r.bruto)
	}
}

func TestHorarios(t *testing.T) {
	c := nova(t, time.Minute)
	seg, ter, dom := c.dia(time.Monday), c.dia(time.Tuesday), c.dia(time.Sunday)
	const salao, sala1, novo1 = 1, 2, 10
	for _, x := range []struct {
		nome          string
		sala          int
		dia, ini, fim string
		tipo          string
	}{
		{"hora cheia", sala1, seg, "10:00", "11:00", ""},
		{"meia hora", sala1, seg, "11:30", "12:00", ""},
		{"primeiro horário", sala1, ter, "09:30", "10:00", ""},
		{"último horário", sala1, ter, "20:30", "21:00", ""},
		{"minuto quebrado", sala1, seg, "10:15", "11:00", "horario"},
		{"antes de abrir", sala1, seg, "09:00", "10:00", "horario"},
		{"depois de fechar", sala1, seg, "20:30", "21:30", "horario"},
		{"fim antes do início", sala1, seg, "15:00", "14:00", "horario"},
		{"passado", sala1, "2020-01-06", "10:00", "11:00", "horario"},
		{"sala do templo novo", novo1, seg, "10:00", "11:00", "sala_bloqueada"},
		{"salão no culto da manhã", salao, dom, "12:30", "13:30", "bloqueio_fixo"},
		{"salão no culto da noite", salao, dom, "17:00", "18:00", "bloqueio_fixo"},
		{"salão no domingo à tarde", salao, dom, "13:00", "17:30", ""},
		{"sala comum no domingo cedo", sala1, dom, "10:00", "11:00", ""},
		{"salão na terça à noite", salao, ter, "19:30", "20:30", "bloqueio_fixo"},
		{"salão na terça à tarde", salao, ter, "15:00", "16:00", ""},
		{"sala inexistente", 99, seg, "10:00", "11:00", "sala"},
	} {
		r := c.entrar(nil, x.sala, x.dia, x.ini, x.fim)
		if tipo, _ := r.erro(); tipo != x.tipo {
			t.Errorf("%s: esperava %q, veio %s", x.nome, x.tipo, r.bruto)
		}
	}
}

func TestReservaECancelamento(t *testing.T) {
	c := nova(t, time.Minute)
	dia := c.dia(time.Wednesday)
	f := c.entrar(nil, 2, dia, "14:00", "15:00")
	if f.m["estado"] != "vez" {
		t.Fatal(f.bruto)
	}
	quer(t, c.salvar(nil, f, map[string]any{"email": "errado"}), 400, "email")
	r := c.salvar(nil, f, nil)
	if r.status != 200 || status(r) != "confirmado" {
		t.Fatal(r.bruto)
	}
	quer(t, c.salvar(nil, f, nil), 409, "fila")
	quer(t, c.entrar(nil, 2, dia, "14:30", "15:30"), 409, "ocupado")
	if g := c.entrar(nil, 2, dia, "15:00", "16:00"); g.status != 200 {
		t.Fatal("horário colado deveria ser aceito:", g.bruto)
	}
	if g := c.entrar(nil, 3, dia, "14:00", "15:00"); g.status != 200 {
		t.Fatal("outra sala deveria ser aceita:", g.bruto)
	}

	codigo := r.m["reserva"].(map[string]any)["codigo"].(string)
	pub := c.chamar(nil, "GET", "/api/comprovante/"+codigo, nil)
	if pub.status != 200 || strings.Contains(pub.bruto, "maria@") || strings.Contains(pub.bruto, r.m["token"].(string)) {
		t.Fatal("o comprovante público não pode mostrar e-mail nem link de cancelamento:", pub.bruto)
	}
	pdf := c.chamar(nil, "GET", "/api/comprovante/"+codigo+"/pdf", nil)
	if pdf.status != 200 || !strings.HasPrefix(pdf.bruto, "%PDF") {
		t.Fatal("pdf")
	}
	if x := c.chamar(nil, "POST", "/api/minha-reserva/"+codigo+"/cancelar", map[string]any{}); x.status != 404 {
		t.Fatal("o código do comprovante não pode cancelar")
	}
	if x := c.chamar(nil, "POST", "/api/minha-reserva/"+r.m["token"].(string)+"/cancelar", map[string]any{}); x.m["status"] != "cancelado" {
		t.Fatal(x.bruto)
	}
	if g := c.entrar(nil, 2, dia, "14:00", "15:00"); g.status != 200 {
		t.Fatal("deveria estar livre de novo:", g.bruto)
	}
}

func TestFilaChamaAProxima(t *testing.T) {
	c := nova(t, 2*time.Second)
	dia := c.dia(time.Thursday)
	ver := func(f resp) resp { return c.chamar(nil, "GET", "/api/fila/"+f.m["token"].(string), nil) }
	um := c.entrar(nil, 2, dia, "14:00", "15:00")
	dois := c.entrar(nil, 2, dia, "14:30", "15:30")
	tres := c.entrar(nil, 2, dia, "14:00", "15:00")
	fora := c.entrar(nil, 2, dia, "16:00", "17:00")
	if um.m["estado"] != "vez" || dois.m["estado"] != "aguardando" || dois.m["posicao"] != 2.0 || tres.m["posicao"] != 3.0 || fora.m["estado"] != "vez" {
		t.Fatal(um.bruto, dois.bruto, tres.bruto, fora.bruto)
	}
	r := c.salvar(nil, dois, nil)
	quer(t, r, 409, "fila_aguardando")
	if _, msg := r.erro(); !strings.Contains(msg, "outra pessoa") {
		t.Fatal("a mensagem precisa dizer o motivo:", msg)
	}
	time.Sleep(2100 * time.Millisecond)
	if v := ver(dois); v.m["estado"] != "vez" || v.m["restante"].(float64) < 1 {
		t.Fatal("a segunda deveria ser chamada com o tempo inteiro:", v.bruto)
	}
	quer(t, c.salvar(nil, um, nil), 409, "fila_expirada")
	if v := ver(tres); v.m["estado"] != "aguardando" || v.m["posicao"] != 2.0 {
		t.Fatal(v.bruto)
	}
	if r := c.salvar(nil, dois, nil); r.status != 200 {
		t.Fatal(r.bruto)
	}
	if v := ver(tres); v.m["estado"] != "ocupado" {
		t.Fatal("a terceira deveria ser avisada:", v.bruto)
	}
}

func TestSairPassaAVez(t *testing.T) {
	c := nova(t, time.Minute)
	dia := c.dia(time.Thursday)
	um := c.entrar(nil, 2, dia, "14:00", "15:00")
	dois := c.entrar(nil, 2, dia, "14:00", "15:00")
	c.chamar(nil, "POST", "/api/fila/"+um.m["token"].(string)+"/sair", nil)
	if v := c.chamar(nil, "GET", "/api/fila/"+dois.m["token"].(string), nil); v.m["estado"] != "vez" {
		t.Fatal(v.bruto)
	}
	tres := c.entrar(nil, 2, dia, "14:00", "15:00")
	c.a.DB.Exec(`UPDATE fila SET visto_em = now() - interval '25 seconds' WHERE token = $1`, dois.m["token"])
	if v := c.chamar(nil, "GET", "/api/fila/"+tres.m["token"].(string), nil); v.m["estado"] != "vez" {
		t.Fatal(v.bruto)
	}
}

func TestMuitasPessoasAoMesmoTempo(t *testing.T) {
	c := nova(t, time.Minute)
	dia := c.dia(time.Friday)
	var mu sync.Mutex
	var wg sync.WaitGroup
	vezes, salvas := 0, 0
	for range 12 {
		wg.Go(func() {
			f := c.entrar(nil, 4, dia, "10:00", "11:00")
			r := c.salvar(nil, f, nil)
			mu.Lock()
			defer mu.Unlock()
			if f.m["estado"] == "vez" {
				vezes++
			}
			if r.status == 200 {
				salvas++
			} else if r.status != 409 {
				t.Error(r.bruto)
			}
		})
	}
	wg.Wait()
	var n int
	c.a.DB.QueryRow(`SELECT count(*) FROM ocorrencias WHERE ativa`).Scan(&n)
	if vezes != 1 || salvas != 1 || n != 1 {
		t.Fatalf("vezes=%d salvas=%d no banco=%d", vezes, salvas, n)
	}
	_, err := c.a.DB.Exec(`INSERT INTO ocorrencias (pedido_id, sala_id, inicio, fim) SELECT pedido_id, sala_id, inicio + interval '30 minutes', fim + interval '30 minutes' FROM ocorrencias`)
	if !sobreposicao(err) {
		t.Fatal("o banco aceitou dois horários cruzados:", err)
	}
}

func TestAprovacao(t *testing.T) {
	c := nova(t, time.Minute)
	adm := c.admin()
	dia := c.dia(time.Monday)
	prazo := func(r resp) time.Duration {
		s, _ := r.m["reserva"].(map[string]any)["expira_em"].(string)
		x, _ := time.Parse(time.RFC3339, s)
		return time.Until(x).Round(time.Hour)
	}
	ate := func(semanas int) string {
		d, _ := time.Parse(formatoDia, dia)
		return d.AddDate(0, 0, 7*semanas).Format(formatoDia)
	}
	if r := c.salvar(nil, c.entrar(nil, 2, dia, "17:00", "18:00"), nil); status(r) != "confirmado" {
		t.Fatal("até as 18h não precisa de aprovação:", r.bruto)
	}
	tarde := c.salvar(nil, c.entrar(nil, 3, dia, "17:30", "18:30"), nil)
	if status(tarde) != "pendente" || prazo(tarde) != 7*24*time.Hour {
		t.Fatal(prazo(tarde), tarde.bruto)
	}
	rec := c.salvar(nil, c.entrar(nil, 4, dia, "10:00", "11:00"), map[string]any{"ate": ate(3)})
	if status(rec) != "pendente" || prazo(rec) != 48*time.Hour || len(rec.m["reserva"].(map[string]any)["ocorrencias"].([]any)) != 4 {
		t.Fatal(prazo(rec), rec.bruto)
	}
	quer(t, c.entrar(nil, 4, ate(2), "10:00", "11:00"), 409, "ocupado")
	if x := c.chamar(nil, "GET", "/api/comprovante/"+rec.m["reserva"].(map[string]any)["codigo"].(string)+"/pdf", nil); x.status != 409 {
		t.Fatal("pendente não tem comprovante")
	}
	quer(t, c.salvar(nil, c.entrar(nil, 5, dia, "10:00", "11:00"), map[string]any{"ate": ate(30)}), 400, "recorrencia")

	f := c.entrar(nil, 4, ate(-1), "10:00", "11:00")
	r := c.salvar(nil, f, map[string]any{"ate": ate(5)})
	quer(t, r, 409, "datas_ocupadas")
	if r = c.salvar(nil, f, map[string]any{"ate": ate(5), "so_livres": true}); len(r.m["reserva"].(map[string]any)["ocorrencias"].([]any)) != 3 {
		t.Fatal(r.bruto)
	}

	for _, rota := range []string{"pedidos", "pessoas"} {
		if x := c.chamar(adm, "GET", "/api/admin/"+rota, nil); strings.Contains(x.bruto, `Z"`) || !strings.Contains(x.bruto, `-03:00"`) {
			t.Fatal("as horas precisam ir no fuso da igreja:", x.bruto)
		}
	}
	var id int64
	c.a.DB.QueryRow(`SELECT id FROM pedidos WHERE codigo = $1`, tarde.m["reserva"].(map[string]any)["codigo"]).Scan(&id)
	if x := c.chamar(nil, "POST", fmt.Sprintf("/api/admin/pedidos/%d", id), map[string]any{"aprovar": true}); x.status != 401 {
		t.Fatal("só admin aprova")
	}
	if x := c.chamar(adm, "POST", fmt.Sprintf("/api/admin/pedidos/%d", id), map[string]any{"aprovar": true}); x.status != 200 {
		t.Fatal(x.bruto)
	}
	quer(t, c.chamar(adm, "POST", fmt.Sprintf("/api/admin/pedidos/%d", id), map[string]any{"aprovar": false}), 409, "pedido")

	c.a.DB.Exec(`UPDATE pedidos SET expira_em = now() - interval '1 second' WHERE codigo = $1`, rec.m["reserva"].(map[string]any)["codigo"])
	if x := c.entrar(nil, 4, ate(2), "10:00", "11:00"); x.status != 200 && x.m["erro"] != nil {
		if tipo, _ := x.erro(); tipo == "ocupado" {
			t.Fatal("deveria ter liberado:", x.bruto)
		}
	}
	if x := c.salvar(adm, c.entrar(adm, 7, dia, "10:00", "11:00"), map[string]any{"ate": ate(2)}); status(x) != "pendente" {
		t.Fatal(x.bruto)
	}
	if x := c.salvar(adm, c.entrar(adm, 6, dia, "19:00", "20:00"), nil); status(x) != "confirmado" {
		t.Fatal(x.bruto)
	}
}

func TestAcessos(t *testing.T) {
	c := nova(t, time.Minute)
	adm := c.admin()
	dia := c.dia(time.Monday)
	c.salvar(nil, c.entrar(nil, 2, dia, "10:00", "11:00"), nil)
	for _, rota := range []string{"pessoas", "pedidos", "admins", "erros", "bloqueios"} {
		if r := c.chamar(nil, "GET", "/api/admin/"+rota, nil); r.status != 401 {
			t.Errorf("%s aberta para visitante", rota)
		}
		if r := c.chamar(adm, "GET", "/api/admin/"+rota, nil); r.status != 200 {
			t.Errorf("%s: %s", rota, r.bruto)
		}
	}
	for _, rota := range []string{"/api/agenda?de=" + dia + "&ate=" + dia, "/api/painel"} {
		if r := c.chamar(nil, "GET", rota, nil); r.status != 200 || strings.Contains(strings.ToLower(r.bruto), "maria") {
			t.Error("visitante não pode ver nomes:", r.bruto)
		}
		if r := c.chamar(adm, "GET", rota, nil); !strings.Contains(r.bruto, "Maria") {
			t.Error("admin precisa ver nomes:", r.bruto)
		}
	}
	quer(t, c.chamar(nil, "POST", "/api/admin/entrar", map[string]string{"email": "admin@teste.com", "senha": "errada-errada"}), 403, "acesso")
	if r := c.chamar(nil, "POST", "/api/admin/entrar", map[string]string{"email": "Admin@teste.com", "senha": "senha-de-teste"}); r.status != 200 {
		t.Error(r.bruto)
	}
	if r := c.chamar(adm, "POST", "/api/admin/admins", map[string]string{"email": "dois@teste.com"}); r.status != 200 || r.m["link"] == nil {
		t.Error(r.bruto)
	}
	quer(t, c.chamar(adm, "POST", "/api/admin/admins", map[string]string{"email": "tres@teste.com"}), 409, "admin")
}

func TestAdminMudaSalasEReservas(t *testing.T) {
	c := nova(t, time.Minute)
	adm := c.admin()
	seg, dom := c.dia(time.Monday), c.dia(time.Sunday)
	c.salvar(nil, c.entrar(nil, 2, seg, "10:00", "11:00"), nil)
	c.salvar(nil, c.entrar(nil, 3, seg, "10:00", "11:00"), nil)
	var id int64
	c.a.DB.QueryRow(`SELECT id FROM ocorrencias WHERE sala_id = 2`).Scan(&id)
	muda := func(sala int, dia, i, f string, forcar bool) resp {
		return c.chamar(adm, "PUT", fmt.Sprintf("/api/admin/ocorrencias/%d", id), map[string]any{"sala": sala, "inicio": dia + "T" + i, "fim": dia + "T" + f, "forcar": forcar})
	}
	quer(t, muda(3, seg, "10:30", "11:30", false), 409, "ocupado")
	r := muda(3, seg, "11:00", "12:00", false)
	texto, _ := r.m["texto"].(string)
	if r.status != 200 || r.m["avisada"] != false || r.m["email"] != "maria@teste.com" || !strings.Contains(texto, "Antes:\n- Templo Antigo – Sala 1") || !strings.Contains(texto, "Agora:\n- Templo Antigo – Sala 2") {
		t.Fatal(r.bruto)
	}
	quer(t, muda(1, dom, "10:00", "11:00", false), 409, "bloqueio_fixo")
	if r := muda(1, dom, "10:00", "11:00", true); r.status != 200 {
		t.Fatal(r.bruto)
	}
	r = c.chamar(adm, "DELETE", fmt.Sprintf("/api/admin/ocorrencias/%d", id), nil)
	if texto, _ = r.m["texto"].(string); r.status != 200 || !strings.Contains(texto, "precisou cancelar esta reserva:\n\n- Templo – Salão principal") {
		t.Fatal(r.bruto)
	}
	quer(t, c.chamar(adm, "PUT", "/api/admin/salas/3", map[string]any{"nome": "Sala 2", "liberada": false}), 409, "confirmar")
	if r := c.chamar(adm, "POST", "/api/admin/predios/novo/liberar", nil); r.status != 200 {
		t.Fatal(r.bruto)
	}
	if r := c.entrar(nil, 10, seg, "10:00", "11:00"); r.status != 200 {
		t.Fatal("templo novo deveria estar liberado:", r.bruto)
	}
	txt := c.chamar(adm, "POST", "/api/admin/agenda", map[string]any{"de": seg, "ate": seg, "salas": []int{3}, "nomes": false})
	if s, _ := txt.m["texto"].(string); !strings.Contains(s, "Templo Antigo – Sala 2") || strings.Contains(s, "Maria") || strings.Contains(s, "Salão") {
		t.Fatal(txt.bruto)
	}
}

func TestPainelDaSemana(t *testing.T) {
	c := nova(t, time.Minute)
	ver := func() map[string]any { return c.chamar(nil, "GET", "/api/painel", nil).m }
	if p := ver(); p["disponiveis"] != 9.0 || p["liberadas"] != 9.0 || p["semana"] != 0.0 {
		t.Fatal(p)
	}
	hoje := c.a.agora()
	dom := time.Date(hoje.Year(), hoje.Month(), hoje.Day()-int(hoje.Weekday()), 0, 0, 0, 0, c.a.fuso)
	marcar := func(sala, dia, h int) {
		i := dom.AddDate(0, 0, dia).Add(time.Duration(h) * time.Hour)
		if _, err := c.a.DB.Exec(`WITH p AS (INSERT INTO pedidos (codigo, token, nome, email, status) VALUES ($1, $1, 'Maria', 'm@t.com', 'confirmado') RETURNING id)
			INSERT INTO ocorrencias (pedido_id, sala_id, inicio, fim) SELECT id, $2, $3, $4 FROM p`, aleatorio(8), sala, i, i.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	marcar(2, 0, 10)
	marcar(2, 6, 20)
	marcar(3, 3, 10)
	marcar(4, 7, 10)
	marcar(5, -1, 10)
	if p := ver(); p["semana"] != 3.0 || p["disponiveis"] != 7.0 {
		t.Fatal(p)
	}
}

func TestLog(t *testing.T) {
	c := nova(t, time.Minute)
	r := c.entrar(nil, 10, c.dia(time.Monday), "10:00", "11:00")
	quer(t, r, 409, "sala_bloqueada")
	c.chamar(nil, "POST", "/api/erros", map[string]string{"tela": "agenda", "detalhe": "linha1\nlinha2"})
	c.a.DB.Exec(`DROP TABLE avisos`)
	q := c.chamar(nil, "GET", "/api/inicio", nil)
	if q.status != 500 || strings.Contains(q.bruto, "avisos") {
		t.Fatal("o detalhe técnico não pode ir para a tela:", q.bruto)
	}
	b, err := os.ReadFile(filepath.Join(c.log, c.a.agora().Format(formatoDia)+".log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{r.m["codigo"].(string), q.m["codigo"].(string), "linha1 / linha2", `"avisos" does not exist`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("faltou %q no log:\n%s", s, b)
		}
	}
}
