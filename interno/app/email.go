package app

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

type EmailConfig struct {
	De string

	Brevo string

	Servidor, Porta, Usuario, Senha string
}

func (e EmailConfig) Ativo() bool { return e.De != "" && (e.Brevo != "" || e.Servidor != "") }

func (a *App) enviar(para, assunto, texto string) {
	if !a.Email.Ativo() {
		return
	}
	go func() {
		if err := a.Email.mandar(para, assunto, texto); err != nil {
			a.log.Registrar("ERRO", codigoCurto(), "envio de e-mail", assunto+": "+err.Error())
		}
	}()
}

func (e EmailConfig) Testar() error {
	return e.mandar(e.De, "Teste do site de reservas", "Se você recebeu esta mensagem, o envio de e-mails do site está funcionando.")
}

func (e EmailConfig) mandar(para, assunto, texto string) error {
	if strings.ContainsAny(para+e.De, "\r\n") {
		return fmt.Errorf("endereço inválido")
	}
	if e.Brevo != "" {
		return e.mandarBrevo(para, assunto, texto)
	}
	var m bytes.Buffer
	fmt.Fprintf(&m, "From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n",
		mime.QEncoding.Encode("utf-8", nomeRemetente), e.De, para, mime.QEncoding.Encode("utf-8", assunto), time.Now().Format(time.RFC1123Z))
	b64 := base64.StdEncoding.EncodeToString([]byte(texto + "\n\nIgreja Batista da Família\n"))
	for len(b64) > 76 {
		m.WriteString(b64[:76] + "\r\n")
		b64 = b64[76:]
	}
	m.WriteString(b64 + "\r\n")

	endereco := net.JoinHostPort(e.Servidor, e.Porta)
	conn, err := net.DialTimeout("tcp", endereco, 15*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Minute))
	seguro := &tls.Config{ServerName: e.Servidor}
	if e.Porta == "465" {
		conn = tls.Client(conn, seguro)
	}
	c, err := smtp.NewClient(conn, e.Servidor)
	if err != nil {
		return err
	}
	defer c.Close()
	if e.Porta != "465" {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(seguro); err != nil {
				return err
			}
		}
	}
	if e.Usuario != "" {
		if err := c.Auth(smtp.PlainAuth("", e.Usuario, e.Senha, e.Servidor)); err != nil {
			return err
		}
	}
	if err := c.Mail(e.De); err != nil {
		return err
	}
	if err := c.Rcpt(para); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(m.Bytes()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (a *App) datasTexto(l []Ocorrencia) string {
	var s strings.Builder
	for _, o := range l {
		fmt.Fprintf(&s, "- %s: %s\n", o.Sala, a.extenso(o.Inicio, o.Fim))
	}
	return s.String()
}

func (a *App) avisarPedido(p Pedido, evento, extra string) {
	assunto, texto := a.montarAviso(p, evento, extra)
	a.enviar(p.Email, assunto, texto)
}

func (a *App) avisarAgora(p Pedido, evento, extra string) map[string]any {
	assunto, texto := a.montarAviso(p, evento, extra)
	r := map[string]any{"avisada": false, "email": p.Email, "assunto": assunto, "texto": texto}
	if !a.Email.Ativo() {
		r["mensagem"] = "O envio de e-mails do site ainda não foi configurado, então " + p.Nome + " não recebeu o aviso."
		return r
	}
	if err := a.Email.mandar(p.Email, assunto, texto); err != nil {
		cod := codigoCurto()
		a.log.Registrar("ERRO", cod, "envio de e-mail", assunto+": "+err.Error())
		r["mensagem"] = "A mudança foi salva, mas o e-mail para " + p.Nome + " não saiu. Código do erro: " + cod
		return r
	}
	return map[string]any{"avisada": true, "mensagem": "Avisamos " + p.Nome + " por e-mail, em " + p.Email + "."}
}

func (a *App) montarAviso(p Pedido, evento, extra string) (assunto, texto string) {
	link := a.URL + "/reserva/" + p.Token
	datas := a.datasTexto(p.ativas())
	if evento == "expirado" || evento == "recusado" || datas == "" {
		datas = a.datasTexto(p.Ocorrencias)
	}
	switch evento {
	case "confirmado":
		assunto = "Sala reservada: " + p.Codigo
		texto = "Sua reserva está confirmada.\n\n" + datas + "\nComprovante e cancelamento: " + link + "\nEste link é só seu. Para mostrar a reserva a outras pessoas, use o botão de compartilhar."
	case "recebido":
		assunto = "Pedido de reserva recebido: " + p.Codigo
		texto = "Recebemos seu pedido. O horário fica guardado até " + p.ExpiraEm.In(a.fuso).Format("02/01/2006 às 15:04") + ", enquanto a igreja analisa.\n\n" + datas + "\nAcompanhe ou cancele: " + link
	case "aprovado":
		assunto = "Reserva aprovada: " + p.Codigo
		texto = "A igreja aprovou seu pedido.\n\n" + datas + "\nComprovante e cancelamento: " + link
	case "recusado":
		assunto = "Pedido de reserva não aprovado: " + p.Codigo
		texto = "A igreja não pôde aprovar este pedido.\n\n" + datas
		if extra != "" {
			texto += "\nMotivo: " + extra + "\n"
		}
		texto += "\nVocê pode escolher outro horário em " + a.URL + "/agenda"
	case "expirado":
		assunto = "Pedido de reserva vencido: " + p.Codigo
		texto = "O prazo de resposta acabou, e o horário voltou a ficar livre.\n\n" + datas + "\nVocê pode pedir de novo em " + a.URL + "/agenda"
	case "cancelado", "cancelado_igreja":
		assunto = "Reserva cancelada: " + p.Codigo
		texto = "O cancelamento foi feito:\n\n" + extra
		if evento == "cancelado_igreja" {
			texto = "A igreja precisou cancelar esta reserva:\n\n" + extra
		}
		if resta := p.ativas(); len(resta) > 0 {
			texto += "\nContinuam reservadas:\n\n" + a.datasTexto(resta) + "\nDetalhes: " + link
		} else if evento == "cancelado_igreja" {
			texto += "\nVocê pode escolher outro horário em " + a.URL + "/agenda"
		}
	case "alterado":
		assunto = "Reserva alterada: " + p.Codigo
		texto = "A igreja mudou sua reserva.\n\nAntes:\n" + extra + "\nAgora:\n" + datas + "\nDetalhes: " + link
	}
	return assunto, "Olá, " + p.Nome + "!\n\n" + texto
}

func (a *App) avisarAdmins(p Pedido) {
	a.avisarZaps(p)
	linhas, err := a.DB.Query(`SELECT email FROM admins`)
	if err != nil {
		a.log.Registrar("ERRO", codigoCurto(), "aviso aos administradores", err.Error())
		return
	}
	defer linhas.Close()
	for linhas.Next() {
		var email string
		if linhas.Scan(&email) == nil {
			a.enviar(email, "Pedido de reserva para aprovar", p.Nome+" pediu:\n\n"+a.datasTexto(p.Ocorrencias)+"\nResponda até "+p.ExpiraEm.In(a.fuso).Format("02/01/2006 às 15:04")+": "+a.URL+"/administracao")
		}
	}
}
