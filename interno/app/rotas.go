package app

import (
	"io/fs"
	"net/http"
	"strings"
)

func (a *App) Rotas() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/inicio", a.api(a.inicio))
	m.HandleFunc("GET /api/painel", a.api(a.painel))
	m.HandleFunc("GET /api/agenda", a.api(a.agenda))
	m.HandleFunc("POST /api/fila", a.api(a.entrarNaFila))
	m.HandleFunc("GET /api/fila/{token}", a.api(a.verFila))
	m.HandleFunc("POST /api/fila/{token}/sair", a.api(a.sairDaFila))
	m.HandleFunc("POST /api/reservas", a.api(a.reservar))
	m.HandleFunc("GET /api/comprovante/{codigo}", a.api(a.verComprovante))
	m.HandleFunc("GET /api/comprovante/{codigo}/pdf", a.baixarPDF)
	m.HandleFunc("GET /api/minha-reserva/{token}", a.api(a.minhaReserva))
	m.HandleFunc("POST /api/minha-reserva/{token}/cancelar", a.api(a.cancelarMinha))
	m.HandleFunc("POST /api/erros", a.api(a.erroDaTela))

	m.HandleFunc("POST /api/admin/entrar", a.api(a.entrar))
	m.HandleFunc("POST /api/admin/sair", a.api(a.sair))
	m.HandleFunc("POST /api/admin/acesso", a.api(a.pedirAcesso))
	m.HandleFunc("POST /api/admin/senha", a.api(a.criarSenha))
	m.HandleFunc("GET /api/admin/pedidos", a.soAdmin(a.pendentes))
	m.HandleFunc("POST /api/admin/pedidos/{id}", a.soAdmin(a.responderPedido))
	m.HandleFunc("PUT /api/admin/ocorrencias/{id}", a.soAdmin(a.alterarOcorrencia))
	m.HandleFunc("DELETE /api/admin/ocorrencias/{id}", a.soAdmin(a.cancelarOcorrencia))
	m.HandleFunc("PUT /api/admin/salas/{id}", a.soAdmin(a.alterarSala))
	m.HandleFunc("POST /api/admin/predios/{predio}/liberar", a.soAdmin(a.liberarPredio))
	m.HandleFunc("POST /api/admin/avisos", a.soAdmin(a.criarAviso))
	m.HandleFunc("DELETE /api/admin/avisos/{id}", a.soAdmin(a.apagarAviso))
	m.HandleFunc("PUT /api/admin/config", a.soAdmin(a.alterarConfig))
	m.HandleFunc("GET /api/admin/bloqueios", a.soAdmin(a.listarBloqueios))
	m.HandleFunc("POST /api/admin/bloqueios", a.soAdmin(a.criarBloqueio))
	m.HandleFunc("DELETE /api/admin/bloqueios/{id}", a.soAdmin(a.apagarBloqueio))
	m.HandleFunc("GET /api/admin/pessoas", a.soAdmin(a.pessoas))
	m.HandleFunc("PUT /api/admin/pessoas", a.soAdmin(a.observar))
	m.HandleFunc("POST /api/admin/agenda", a.soAdmin(a.enviarAgenda))
	m.HandleFunc("GET /api/admin/admins", a.soAdmin(a.listarAdmins))
	m.HandleFunc("POST /api/admin/admins", a.soAdmin(a.convidarAdmin))
	m.HandleFunc("DELETE /api/admin/admins/{id}", a.soAdmin(a.removerAdmin))
	m.HandleFunc("GET /api/admin/erros", a.soAdmin(a.listarErros))
	m.HandleFunc("/api/", a.api(func(http.ResponseWriter, *http.Request) (any, error) {
		return nil, falha(404, "rota", "Este endereço não existe.")
	}))
	m.HandleFunc("/", a.paginas)

	protegido := http.NewCrossOriginProtection().Handler(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(a.URL, "https://") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		protegido.ServeHTTP(w, r)
	})
}

func (a *App) baixarPDF(w http.ResponseWriter, r *http.Request) {
	v, err := a.comprovantePDF(w, r)
	if err != nil {
		a.responderErro(w, r, err)
		return
	}
	p := v.(arquivoPDF)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+p.nome+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(p.conteudo)
}

func (a *App) paginas(w http.ResponseWriter, r *http.Request) {
	nome := strings.TrimPrefix(r.URL.Path, "/")
	if st, err := fs.Stat(a.Site, nome); nome != "" && err == nil && !st.IsDir() {
		if strings.HasPrefix(nome, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, a.Site, nome)
		return
	}
	index, err := fs.ReadFile(a.Site, "index.html")
	if err != nil {
		http.Error(w, "O site ainda não foi compilado. Na pasta web, rode: npm install e npm run build", 503)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(index)
}
