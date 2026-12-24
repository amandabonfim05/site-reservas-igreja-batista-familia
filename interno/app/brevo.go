package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const nomeRemetente = "Reservas da Igreja Batista da Família"

var (
	enderecoBrevo = "https://api.brevo.com/v3/smtp/email"
	clienteBrevo  = &http.Client{Timeout: 20 * time.Second}
	links         = regexp.MustCompile(`https?://[^\s<]+`)
)

func (e EmailConfig) mandarBrevo(para, assunto, texto string) error {
	type pessoa struct {
		Nome  string `json:"name,omitempty"`
		Email string `json:"email"`
	}
	corpo, err := json.Marshal(map[string]any{
		"sender":      pessoa{nomeRemetente, e.De},
		"replyTo":     pessoa{nomeRemetente, e.De},
		"to":          []pessoa{{Email: para}},
		"subject":     assunto,
		"textContent": texto + "\n\nIgreja Batista da Família\n",
		"htmlContent": paginaEmail(assunto, texto),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", enderecoBrevo, bytes.NewReader(corpo))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", e.Brevo)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	r, err := clienteBrevo.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		motivo, _ := io.ReadAll(io.LimitReader(r.Body, 1000))
		return fmt.Errorf("o Brevo recusou o envio (%d): %s", r.StatusCode, motivo)
	}
	return nil
}

func paginaEmail(titulo, texto string) string {
	corpo := links.ReplaceAllStringFunc(html.EscapeString(texto), func(l string) string {
		return `<a href="` + l + `" style="color:#00738d">` + l + `</a>`
	})
	corpo = strings.ReplaceAll(corpo, "\n", "<br>\n")
	return `<!doctype html><html lang="pt-BR"><body style="margin:0;padding:24px 12px;background:#f7f5f0;font-family:Arial,sans-serif;color:#2d2d2d">
<div style="max-width:560px;margin:0 auto;background:#ffffff;border-radius:16px;overflow:hidden">
<div style="background:#2d2d2d;border-bottom:4px solid #c5a56e;padding:20px 24px;color:#ffffff"><div style="font-size:13px">Igreja Batista da Família</div><div style="font-size:20px;font-weight:bold">` + html.EscapeString(titulo) + `</div></div>
<div style="padding:24px;font-size:15px;line-height:1.6;word-break:break-word">` + corpo + `</div>
</div></body></html>`
}
