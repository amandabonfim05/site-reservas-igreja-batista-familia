# Igreja Batista da Família Room Booking

[Português](README.md) | **English**

A website for booking the rooms and the main hall of a church in Salvador, Brazil. People book without creating an account, and administrators approve requests, change times and post notices. The interface is in Portuguese.

![Weekly schedule for every building](docs/agenda.png)

## Features

- **Booking without login:** only a name and an email. A personal link lets people cancel.
- **One-minute queue:** whoever picks a time slot has 1 minute to finish. Everyone else waits in line and is called automatically.
- **No conflicts:** the database itself rejects two overlapping bookings for the same room.
- **Weekly bookings:** repeat for up to 6 months, with administrator approval.
- **Receipt:** as a PDF, on WhatsApp or by email.
- **Administration:** approve requests, open rooms, set service times, post notices and send the schedule.
- **Error log:** one file per day in the `log` folder, with a copy in the database.

| Dashboard | Booking with a countdown |
|---|---|
| ![Dashboard](docs/dashboard.png) | ![Booking](docs/reserva.png) |

The names in the images are fictional.

## Tech stack

| Part | Technology |
|---|---|
| Server | Go, using the standard library and `lib/pq` |
| Interface | React, React Router and Vite |
| Database | PostgreSQL, with an `EXCLUDE` constraint on time ranges |
| Email | Brevo API or SMTP |

## Getting started

You need [Go](https://go.dev/dl/) 1.25 or newer and a PostgreSQL database. The interface is already built in `web/dist`.

```bash
cp .env.exemplo .env
```

Fill in `DATABASE_URL` and `ADMIN_EMAIL` in `.env`, then start the site:

```bash
go run .
```

Open http://localhost:8080. Tables and rooms are created automatically. In another terminal, generate the link to set the administrator password:

```bash
go run . convite YOUR-EMAIL
```

### `.env` variables

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | PostgreSQL address. Neon addresses work as provided. |
| `ADMIN_EMAIL` | First administrator, created only when none exists yet. |
| `URL_PUBLICA` | Site address used in email links. Detected automatically on Render. |
| `PORT` | Server port. Defaults to 8080. |
| `BREVO_API_KEY`, `EMAIL_REMETENTE` | Sending through the Brevo API. |
| `META_WHATSAPP_TOKEN`, `META_WHATSAPP_NUMERO_ID`, `META_WHATSAPP_ADMINS` | Optional. Sends admins a WhatsApp message (official Meta API) when a request needs approval. Numbers include the country code, separated by commas. |
| `META_WHATSAPP_MODELO` | Name of the template approved by Meta, in Brazilian Portuguese (pt_BR), with one variable, the deadline. Default: `pedido_para_aprovar`. |
| `SMTP_*` | Sending through SMTP, such as Gmail. |
| `ATRAS_DE_PROXY` | Set to `1` only behind Nginx, Caddy or a load balancer. |

### Email

These commands send a test message and save the settings to `.env`:

```bash
go run . configurar-brevo
go run . configurar-email
```

The first one uses Brevo. The second one uses Gmail with an app password. Without email settings the site still works, but it sends no messages.

### Changing the interface

```bash
cd web
npm install
npm run dev
```

With the Go server running, open http://localhost:5173. To create the final build, run `npm run build` and restart the server.

## Booking rules

| Rule | Initial value |
|---|---|
| Time slots | Every half hour, from 9:30 am to 9 pm |
| After 6 pm | Needs approval within 7 days |
| Weekly bookings | Need approval within 2 days, or 7 if they go past 6 pm |
| Main hall on Sundays | Closed from 9 am to 1 pm and from 5:30 pm to 9 pm |
| Main hall on Tuesdays | Closed from 7 pm to 9 pm |
| New building | Rooms stay locked until an administrator opens them |

Administrators can change opening hours, service times and room availability on the Administration page.

## Tests

Use a database reserved **for tests only**, because it is wiped on every run:

```bash
TESTE_DATABASE_URL="postgres://..." go test ./...
```

## Deploying to Render

1. On Render, choose **New > Blueprint** and point it to this repository. `render.yaml` holds the configuration.
2. Fill in `DATABASE_URL`, `BREVO_API_KEY`, `EMAIL_REMETENTE` and `ADMIN_EMAIL` when asked.

On the free plan, SMTP is blocked and the `log` folder is erased on every restart. Use Brevo and the error list on the Administration page.

## Structure

```
main.go            entry point and commands
interno/app        rules, queue, bookings, email, PDF and tests
interno/app/migracoes   database tables
web/src            React interface
web/dist           built interface
```

The logo belongs to Igreja Batista da Família and may only be used with permission.
