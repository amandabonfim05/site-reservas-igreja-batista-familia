package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestZap(t *testing.T) {
	l, err := LerZaps(" +55 71 99999-1111:abc , 5571888882222:def ")
	if err != nil || len(l) != 2 || l[0] != (Zap{"+5571999991111", "abc"}) || l[1] != (Zap{"+5571888882222", "def"}) {
		t.Fatal(l, err)
	}
	if l, err := LerZaps(""); err != nil || l != nil {
		t.Fatal(l, err)
	}
	if _, err := LerZaps("+5571999991111"); err == nil {
		t.Fatal("aceitou número sem chave")
	}

	recebido := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("apikey") != "abc" {
			w.WriteHeader(203)
			return
		}
		recebido <- q.Get("phone") + " " + q.Get("text")
	}))
	antes := enderecoZap
	enderecoZap = s.URL
	defer func() { enderecoZap = antes }()

	expira := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	a := &App{Opcoes: Opcoes{URL: "https://igreja.teste", Zaps: l[:1]}, fuso: time.UTC}
	a.avisarZaps(Pedido{Nome: "Maria Teste", Email: "maria@teste.com", ExpiraEm: &expira})
	select {
	case m := <-recebido:
		if !strings.HasPrefix(m, "+5571999991111 ") || !strings.Contains(m, "31/12/2026 às 15:00: https://igreja.teste/administracao") || strings.Contains(strings.ToLower(m), "maria") {
			t.Fatal(m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("o aviso não chegou")
	}
	if err := l[1].mandar("oi"); err == nil {
		t.Fatal("não percebeu a recusa")
	}
	s.Close()
	if err := l[1].mandar("oi"); err == nil || strings.Contains(err.Error(), "def") {
		t.Fatal("erro ausente ou com a chave exposta:", err)
	}
}
