package app

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmail(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	recebido := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		fmt.Fprint(c, "220 teste\r\n")
		var tudo strings.Builder
		dados := false
		for {
			s, err := r.ReadString('\n')
			if err != nil {
				return
			}
			tudo.WriteString(s)
			switch {
			case dados && s == ".\r\n":
				dados = false
				fmt.Fprint(c, "250 ok\r\n")
				recebido <- tudo.String()
			case dados:
			case strings.HasPrefix(s, "DATA"):
				dados = true
				fmt.Fprint(c, "354 pode mandar\r\n")
			case strings.HasPrefix(s, "QUIT"):
				fmt.Fprint(c, "221 tchau\r\n")
				return
			default:
				fmt.Fprint(c, "250 ok\r\n")
			}
		}
	}()
	h, p, _ := net.SplitHostPort(l.Addr().String())
	texto := strings.Repeat("Sala reservada às 14h, próxima terça. ", 10)
	if err := (EmailConfig{Servidor: h, Porta: p, De: "igreja@teste.com"}).mandar("maria@teste.com", "Reserva não aprovada", texto); err != nil {
		t.Fatal(err)
	}
	m := <-recebido
	if !strings.Contains(m, "RCPT TO:<maria@teste.com>") || !strings.Contains(m, "Subject: =?utf-8?q?Reserva_n=C3=A3o_aprovada?=") {
		t.Fatal(m)
	}
	_, corpo, _ := strings.Cut(m, "base64\r\n\r\n")
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.TrimSuffix(corpo, ".\r\n"), "\r\n", ""))
	if err != nil || !strings.HasPrefix(string(b), texto) {
		t.Fatal(err, string(b))
	}
}

func TestBrevo(t *testing.T) {
	var chave string
	var corpo map[string]any
	status := 201
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chave = r.Header.Get("api-key")
		json.NewDecoder(r.Body).Decode(&corpo)
		w.WriteHeader(status)
		fmt.Fprint(w, `{"message":"Key not found"}`)
	}))
	defer s.Close()
	antes := enderecoBrevo
	enderecoBrevo = s.URL
	defer func() { enderecoBrevo = antes }()

	e := EmailConfig{Brevo: "segredo", De: "igreja@teste.com"}
	if !e.Ativo() {
		t.Fatal("deveria estar ativo")
	}
	if err := e.mandar("maria@teste.com", "Reserva às 14h", "Olá, <b>Maria</b>!\nhttp://site/reserva/abc"); err != nil {
		t.Fatal(err)
	}
	pagina, _ := corpo["htmlContent"].(string)
	para := corpo["to"].([]any)[0].(map[string]any)["email"]
	if chave != "segredo" || para != "maria@teste.com" || corpo["subject"] != "Reserva às 14h" || corpo["textContent"] == "" ||
		!strings.Contains(pagina, "&lt;b&gt;Maria") || !strings.Contains(pagina, `<a href="http://site/reserva/abc"`) {
		t.Fatal(chave, corpo)
	}
	status = 401
	if err := e.mandar("maria@teste.com", "x", "y"); err == nil || !strings.Contains(err.Error(), "Key not found") || strings.Contains(err.Error(), "segredo") {
		t.Fatal(err)
	}
}

func TestEnderecoDaPessoa(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:99"
	r.Header.Set("CF-Connecting-IP", "200.1.1.1")
	if ip := (&App{}).ip(r); ip != "10.0.0.1" {
		t.Error("fora do Render o cabeçalho pode ser inventado:", ip)
	}
	if ip := (&App{Opcoes: Opcoes{NoRender: true}}).ip(r); ip != "200.1.1.1" {
		t.Error(ip)
	}
}
