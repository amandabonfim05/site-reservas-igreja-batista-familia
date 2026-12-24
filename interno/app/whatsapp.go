package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Zap struct{ Numero, Chave string }

var (
	enderecoZap = "https://api.callmebot.com/whatsapp.php"
	clienteZap  = &http.Client{Timeout: 40 * time.Second}
)

func LerZaps(s string) ([]Zap, error) {
	var l []Zap
	for _, parte := range strings.Split(s, ",") {
		if parte = strings.TrimSpace(parte); parte == "" {
			continue
		}
		numero, chave, _ := strings.Cut(parte, ":")
		numero = strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, numero)
		chave = strings.TrimSpace(chave)
		if len(numero) < 10 || chave == "" {
			return l, errors.New("CALLMEBOT_ADMINS deve ter o formato +5571999999999:chave, com vírgula entre um administrador e outro")
		}
		l = append(l, Zap{"+" + numero, chave})
	}
	return l, nil
}

func (z Zap) mandar(texto string) error {
	r, err := clienteZap.Get(enderecoZap + "?" + url.Values{"phone": {z.Numero}, "text": {texto}, "apikey": {z.Chave}}.Encode())
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer r.Body.Close()
	corpo, _ := io.ReadAll(io.LimitReader(r.Body, 5000))
	if r.StatusCode != 200 || strings.Contains(strings.ToLower(string(corpo)), "apikey is invalid") {
		return fmt.Errorf("o CallMeBot recusou o envio (%d)", r.StatusCode)
	}
	return nil
}

func (a *App) avisarZaps(p Pedido) {
	texto := "Novo pedido de reserva para aprovar. Responda até " + p.ExpiraEm.In(a.fuso).Format("02/01/2006 às 15:04") + ": " + a.URL + "/administracao"
	for _, z := range a.Zaps {
		go func() {
			if err := z.mandar(texto); err != nil {
				a.log.Registrar("ERRO", codigoCurto(), "aviso por WhatsApp", err.Error())
			}
		}()
	}
}
