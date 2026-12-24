# Reservas da Igreja Batista da Família

**Português** | [English](README.en.md)

Site para reservar as salas e o templo da igreja. As pessoas reservam sem criar conta, e os administradores aprovam pedidos, mudam horários e publicam avisos.

![Agenda da semana com todos os templos](docs/agenda.png)

## O que o site faz

- **Reserva sem login:** só nome e e-mail. Um link pessoal permite cancelar.
- **Fila de 1 minuto:** quem escolhe um horário tem 1 minuto para concluir. As outras pessoas esperam na fila e são chamadas automaticamente.
- **Sem conflito:** o próprio banco de dados recusa duas reservas que se cruzam na mesma sala.
- **Reserva semanal:** repete por até 6 meses, com aprovação do administrador.
- **Comprovante:** em PDF, por WhatsApp ou por e-mail.
- **Administração:** aprova pedidos, libera salas, define horários de culto, publica avisos e envia a agenda.
- **Registro de erros:** um arquivo por dia na pasta `log`, com cópia no banco.

| Dashboard | Reserva com tempo para concluir |
|---|---|
| ![Dashboard](docs/dashboard.png) | ![Reserva](docs/reserva.png) |

Os nomes nas imagens são fictícios.

## Tecnologias

| Parte | Tecnologia |
|---|---|
| Servidor | Go, com a biblioteca padrão e `lib/pq` |
| Telas | React, React Router e Vite |
| Banco | PostgreSQL, com restrição `EXCLUDE` sobre intervalos de tempo |
| E-mail | API do Brevo ou SMTP |

## Como rodar

Você precisa do [Go](https://go.dev/dl/) 1.25 ou mais novo e de um banco PostgreSQL. As telas já estão compiladas em `web/dist`.

```bash
cp .env.exemplo .env
```

Preencha `DATABASE_URL` e `ADMIN_EMAIL` no `.env` e ligue o site:

```bash
go run .
```

Abra http://localhost:8080. As tabelas e as salas são criadas sozinhas. Em outro terminal, gere o link para criar a senha do administrador:

```bash
go run . convite SEU-EMAIL
```

### Variáveis do `.env`

| Variável | Para que serve |
|---|---|
| `DATABASE_URL` | Endereço do PostgreSQL. O do Neon funciona como ele entrega. |
| `ADMIN_EMAIL` | Primeiro administrador, criado só quando ainda não existe nenhum. |
| `URL_PUBLICA` | Endereço do site nos links dos e-mails. No Render, é descoberto sozinho. |
| `PORT` | Porta do servidor. O padrão é 8080. |
| `BREVO_API_KEY`, `EMAIL_REMETENTE` | Envio pela API do Brevo. |
| `META_WHATSAPP_TOKEN`, `META_WHATSAPP_NUMERO_ID`, `META_WHATSAPP_ADMINS` | Opcional. Avisa os administradores pelo WhatsApp (API oficial da Meta) quando há pedido para aprovar. Os números levam 55 e DDD, com vírgula entre um e outro. |
| `META_WHATSAPP_MODELO` | Nome do modelo aprovado na Meta, em português (pt_BR) e com uma variável, o prazo. Padrão: `pedido_para_aprovar`. |
| `SMTP_*` | Envio por SMTP, como o Gmail. |
| `ATRAS_DE_PROXY` | Use `1` só com Nginx, Caddy ou balanceador na frente. |

### E-mail

Estes comandos mandam um teste e gravam a configuração no `.env`:

```bash
go run . configurar-brevo
go run . configurar-email
```

O primeiro usa o Brevo. O segundo usa o Gmail, com uma senha de app. Sem e-mail configurado, o site funciona, mas não envia avisos.

### Mudar as telas

```bash
cd web
npm install
npm run dev
```

Com o servidor em Go ligado, abra http://localhost:5173. Para gerar a versão final, rode `npm run build` e reinicie o servidor.

## Regras de reserva

| Regra | Valor inicial |
|---|---|
| Horários | De meia em meia hora, das 9h30 às 21h |
| Depois das 18h | Precisa de aprovação em até 7 dias |
| Reserva semanal | Precisa de aprovação em até 2 dias, ou 7 se passar das 18h |
| Salão principal no domingo | Fechado das 9h às 13h e das 17h30 às 21h |
| Salão principal na terça | Fechado das 19h às 21h |
| Templo Novo | Salas bloqueadas até o administrador liberar |

O administrador muda o horário de funcionamento, os cultos e a liberação das salas na tela Administração.

## Testes

Use um banco **só para testes**, porque ele é apagado a cada execução:

```bash
TESTE_DATABASE_URL="postgres://..." go test ./...
```

## Publicar no Render

1. No Render, escolha **New > Blueprint** e aponte para este repositório. O `render.yaml` já traz a configuração.
2. Preencha `DATABASE_URL`, `BREVO_API_KEY`, `EMAIL_REMETENTE` e `ADMIN_EMAIL` quando ele pedir.

No plano gratuito, o SMTP não funciona e a pasta `log` se apaga a cada reinício. Use o Brevo e o registro de erros da tela Administração.

## Estrutura

```
main.go            início do programa e comandos
interno/app        regras, fila, reservas, e-mail, PDF e testes
interno/app/migracoes   tabelas do banco
web/src            telas em React
web/dist           telas compiladas
```

A logo pertence à Igreja Batista da Família e só pode ser usada com autorização.
