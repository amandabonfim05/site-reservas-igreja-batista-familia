package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ZapConfig struct {
	Token, NumeroID, Modelo string

	Admins []string
}

var (
	enderecoMeta = "https://graph.facebook.com/v23.0/"
	clienteMeta  = &http.Client{Timeout: 20 * time.Second}
)

func LerZap(token, numeroID, modelo, admins string) (ZapConfig, error) {
	z := ZapConfig{Token: strings.TrimSpace(token), NumeroID: strings.TrimSpace(numeroID), Modelo: strings.TrimSpace(modelo)}
	for _, parte := range strings.Split(admins, ",") {
		if strings.TrimSpace(parte) == "" {
			continue
		}
		numero := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, parte)
		if len(numero) < 12 {
			return ZapConfig{}, errors.New("META_WHATSAPP_ADMINS deve ter números com 55 e DDD, como 5571999999999, com vírgula entre um e outro")
		}
		z.Admins = append(z.Admins, numero)
	}
	if z.Token == "" && z.NumeroID == "" && z.Admins == nil {
		return ZapConfig{}, nil
	}
	if z.Token == "" || z.NumeroID == "" || z.Admins == nil {
		return ZapConfig{}, errors.New("preencha META_WHATSAPP_TOKEN, META_WHATSAPP_NUMERO_ID e META_WHATSAPP_ADMINS juntos")
	}
	return z, nil
}

func (z ZapConfig) mandar(para, prazo string) error {
	corpo, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"to":                para,
		"type":              "template",
		"template": map[string]any{
			"name":     z.Modelo,
			"language": map[string]string{"code": "pt_BR"},
			"components": []any{map[string]any{
				"type":       "body",
				"parameters": []any{map[string]string{"type": "text", "text": prazo}},
			}},
		},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", enderecoMeta+z.NumeroID+"/messages", bytes.NewReader(corpo))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+z.Token)
	req.Header.Set("Content-Type", "application/json")
	r, err := clienteMeta.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		motivo, _ := io.ReadAll(io.LimitReader(r.Body, 1000))
		return fmt.Errorf("a Meta recusou o envio (%d): %s", r.StatusCode, motivo)
	}
	return nil
}

func (a *App) avisarZaps(p Pedido) {
	prazo := p.ExpiraEm.In(a.fuso).Format("02/01/2006 às 15:04")
	for _, numero := range a.Zap.Admins {
		go func() {
			if err := a.Zap.mandar(numero, prazo); err != nil {
				a.log.Registrar("ERRO", codigoCurto(), "aviso por WhatsApp", err.Error())
			}
		}()
	}
}
