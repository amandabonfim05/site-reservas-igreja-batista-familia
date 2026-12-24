package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"reservas-igreja/interno/app"
	"reservas-igreja/web"

	_ "github.com/lib/pq"
)

func main() {
	if err := rodar(); err != nil {
		log.Fatal(err)
	}
}

func rodar() error {
	if len(os.Args) == 2 && (os.Args[1] == "configurar-email" || os.Args[1] == "configurar-brevo") {
		return configurarEmail(os.Args[1] == "configurar-brevo")
	}
	lerEnv(".env")
	banco := os.Getenv("DATABASE_URL")
	if banco == "" {
		return errors.New("falta DATABASE_URL: copie .env.exemplo para .env e preencha")
	}
	db, err := sql.Open("postgres", ajustarNeon(banco))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)

	zap, err := app.LerZap(os.Getenv("META_WHATSAPP_TOKEN"), os.Getenv("META_WHATSAPP_NUMERO_ID"), env("META_WHATSAPP_MODELO", "pedido_para_aprovar"), os.Getenv("META_WHATSAPP_ADMINS"))
	if err != nil {
		log.Println("Avisos por WhatsApp com problema:", err)
	}
	a, err := app.Novo(app.Opcoes{
		Zap: zap,
		DB:  db, Site: web.Site(),
		URL:        env("URL_PUBLICA", env("RENDER_EXTERNAL_URL", "http://localhost:8080")),
		AdminEmail: os.Getenv("ADMIN_EMAIL"),
		PastaLog:   env("PASTA_LOG", "log"),
		ConfiaIP:   os.Getenv("ATRAS_DE_PROXY") == "1",
		NoRender:   os.Getenv("RENDER") == "true",
		Email: app.EmailConfig{Brevo: os.Getenv("BREVO_API_KEY"), Servidor: os.Getenv("SMTP_SERVIDOR"), Porta: env("SMTP_PORTA", "587"),
			Usuario: os.Getenv("SMTP_USUARIO"), Senha: os.Getenv("SMTP_SENHA"), De: env("EMAIL_REMETENTE", os.Getenv("SMTP_DE"))},
	})
	if err != nil {
		return err
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	if err := a.Migrar(ctx); err != nil {
		return fmt.Errorf("não consegui preparar o banco: %w", err)
	}

	if len(os.Args) > 1 {
		if os.Args[1] != "convite" || len(os.Args) != 3 {
			return errors.New("comando desconhecido; use: convite EMAIL configurar-email ou configurar-brevo")
		}
		link, err := a.Convite(ctx, os.Args[2])
		if err != nil {
			return err
		}
		fmt.Println("Abra este link para criar a senha (vale 24 horas):\n" + link)
		return nil
	}

	go a.Rotina(ctx)
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: a.Rotas(),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelar()
		srv.Shutdown(c)
	}()
	log.Println("Site no ar em http://localhost" + srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func ajustarNeon(s string) string {
	u, err := url.Parse(s)
	if err != nil || !strings.HasSuffix(u.Hostname(), ".neon.tech") {
		return s
	}
	q := u.Query()
	q.Del("channel_binding")
	u.RawQuery = q.Encode()
	u.Host = strings.Replace(u.Host, "-pooler.", ".", 1)
	return u.String()
}

func configurarEmail(brevo bool) error {
	remetente, segredo := "Gmail que vai enviar os avisos: ", "Senha de app do Google"
	if brevo {
		remetente, segredo = "E-mail do remetente cadastrado no Brevo: ", "Chave da API do Brevo"
	}
	r := bufio.NewReader(os.Stdin)
	fmt.Print(remetente)
	email, _ := r.ReadString('\n')
	email = strings.TrimSpace(email)
	esconder := func(modo string) {
		c := exec.Command("stty", modo)
		c.Stdin = os.Stdin
		c.Run()
	}
	fmt.Print(segredo + " (não aparece enquanto você cola): ")
	esconder("-echo")
	senha, _ := r.ReadString('\n')
	esconder("echo")
	fmt.Println()
	senha = strings.Join(strings.Fields(senha), "")
	if !strings.Contains(email, "@") || senha == "" {
		return errors.New("faltou o e-mail ou a " + strings.ToLower(segredo) + "; rode o comando de novo")
	}
	fmt.Println("Enviando um e-mail de teste para " + email + "...")
	e := app.EmailConfig{Servidor: "smtp.gmail.com", Porta: "587", Usuario: email, Senha: senha, De: email}
	valores := [][2]string{{"SMTP_SERVIDOR", e.Servidor}, {"SMTP_PORTA", e.Porta}, {"SMTP_USUARIO", e.Usuario}, {"SMTP_SENHA", e.Senha}, {"SMTP_DE", e.De}}
	if brevo {
		e = app.EmailConfig{Brevo: senha, De: email}
		valores = [][2]string{{"BREVO_API_KEY", senha}, {"EMAIL_REMETENTE", email}}
	}
	if err := e.Testar(); err != nil {
		if brevo {
			return fmt.Errorf("o envio falhou, e nada foi gravado: %w", err)
		}
		return fmt.Errorf("o Gmail não aceitou, e nada foi gravado. Confira se é uma senha de app, não a senha normal: %w", err)
	}
	if err := gravarEnv(".env", valores); err != nil {
		return err
	}
	fmt.Println("Pronto! Confira sua caixa de entrada e o spam. Desligue e ligue o site para começar a enviar.")
	return nil
}

func gravarEnv(arquivo string, valores [][2]string) error {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return errors.New("não achei o arquivo .env; entre na pasta do projeto antes de rodar o comando")
	}
	linhas := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	for _, v := range valores {
		nova, achou := v[0]+"="+v[1], false
		for i, l := range linhas {
			if strings.HasPrefix(l, v[0]+"=") {
				linhas[i], achou = nova, true
			}
		}
		if !achou {
			linhas = append(linhas, nova)
		}
	}
	return os.WriteFile(arquivo, []byte(strings.Join(linhas, "\n")+"\n"), 0o600)
}

func env(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}

func lerEnv(arquivo string) {
	f, err := os.Open(arquivo)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		linha := strings.TrimSpace(strings.TrimPrefix(s.Text(), "\ufeff"))
		k, v, ok := strings.Cut(linha, "=")
		if !ok || strings.HasPrefix(linha, "#") {
			continue
		}
		k = strings.TrimSpace(k)
		if _, existe := os.LookupEnv(k); !existe {
			os.Setenv(k, strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
}
