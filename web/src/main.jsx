import { Component, lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import '@fontsource-variable/inter/wght.css'
import './estilo.css'
import { registrarErro } from './api'
import { Site, useSite } from './site'
import Moldura from './partes/Moldura'
import Dashboard from './telas/Dashboard'
import Agenda from './telas/Agenda'
import Reserva from './telas/Reserva'
import { CriarSenha, Entrar } from './telas/Entrar'

const Clientes = lazy(() => import('./telas/Clientes'))
const Administracao = lazy(() => import('./telas/Administracao'))

window.addEventListener('error', (e) => registrarErro(`${e.message} em ${e.filename?.split('/').pop()}:${e.lineno}`))
window.addEventListener('unhandledrejection', (e) => registrarErro(e.reason?.stack ?? e.reason))

class Protecao extends Component {
  state = { quebrou: false }
  static getDerivedStateFromError() {
    return { quebrou: true }
  }
  componentDidCatch(erro) {
    registrarErro(erro.stack ?? erro)
  }
  render() {
    if (!this.state.quebrou) return this.props.children
    return (
      <main className="carregando">
        <p>Esta tela parou de funcionar. O erro já foi registrado para a igreja verificar.</p>
        <button className="botao" onClick={() => location.assign('/')}>Voltar ao início</button>
      </main>
    )
  }
}

function SoAdmin({ children }) {
  return useSite().admin ? <Suspense fallback={<p className="vazio">Carregando…</p>}>{children}</Suspense> : <Navigate to="/entrar" replace />
}

createRoot(document.getElementById('raiz')).render(
  <StrictMode>
    <Protecao>
      <BrowserRouter>
        <Site>
          <Routes>
            <Route element={<Moldura />}>
              <Route index element={<Dashboard />} />
              <Route path="agenda" element={<Agenda />} />
              <Route path="clientes" element={<SoAdmin><Clientes /></SoAdmin>} />
              <Route path="administracao" element={<SoAdmin><Administracao /></SoAdmin>} />
            </Route>
            <Route path="reserva/:token" element={<Reserva minha />} />
            <Route path="comprovante/:codigo" element={<Reserva />} />
            <Route path="entrar" element={<Entrar />} />
            <Route path="criar-senha" element={<CriarSenha />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Site>
      </BrowserRouter>
    </Protecao>
  </StrictMode>,
)
