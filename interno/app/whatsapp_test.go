package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestZap(t *testing.T) {
	z, err := LerZap("segredo", "123", "pedido_para_aprovar", " +55 71 99999-1111, 5571888882222 ")
	if err != nil || len(z.Admins) != 2 || z.Admins[0] != "5571999991111" || z.Admins[1] != "5571888882222" {
		t.Fatal(z, err)
	}
	if z, err := LerZap("", "", "pedido_para_aprovar", ""); err != nil || z.Admins != nil {
		t.Fatal(z, err)
	}
	if z, err := LerZap("segredo", "", "m", "5571999991111"); err == nil || z.Admins != nil {
		t.Fatal("aceitou configuração pela metade")
	}
	if _, err := LerZap("segredo", "123", "m", "71999991111"); err == nil {
		t.Fatal("aceitou número sem 55")
	}

	recebido := make(chan string, 2)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer segredo" || r.URL.Path != "/123/messages" || r.Method != "POST" {
			http.Error(w, `{"error":{"message":"token inválido"}}`, 401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		recebido <- string(b)
	}))
	defer s.Close()
	antes := enderecoMeta
	enderecoMeta = s.URL + "/"
	defer func() { enderecoMeta = antes }()

	expira := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	z.Admins = z.Admins[:1]
	a := &App{Opcoes: Opcoes{Zap: z}, fuso: time.UTC}
	a.avisarZaps(Pedido{Nome: "Maria Teste", Email: "maria@teste.com", ExpiraEm: &expira})
	select {
	case m := <-recebido:
		var d struct {
			To, Type string
			Template struct {
				Name       string
				Language   struct{ Code string }
				Components []struct {
					Type       string
					Parameters []struct{ Type, Text string }
				}
			}
		}
		if err := json.Unmarshal([]byte(m), &d); err != nil {
			t.Fatal(err)
		}
		if d.To != "5571999991111" || d.Type != "template" || d.Template.Name != "pedido_para_aprovar" || d.Template.Language.Code != "pt_BR" ||
			d.Template.Components[0].Parameters[0].Text != "31/12/2026 às 15:00" || strings.Contains(strings.ToLower(m), "maria") {
			t.Fatal(m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("o aviso não chegou")
	}
	z.Token = "outro"
	if err := z.mandar("5571999991111", "hoje"); err == nil || !strings.Contains(err.Error(), "token inválido") || strings.Contains(err.Error(), "outro") {
		t.Fatal(err)
	}
}
