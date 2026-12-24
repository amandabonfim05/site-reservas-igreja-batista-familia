import { Link, NavLink, Outlet } from 'react-router'
import { CalendarDays, LayoutDashboard, LogIn, Megaphone, Settings, Users } from 'lucide-react'
import { useSite } from '../site'
import logo from '../logo.png'

export default function Moldura() {
  const { admin } = useSite()
  return (
    <div className="moldura">
      <aside>
        <div className="marca">
          <img src={logo} alt="Igreja Batista da Família" />
        </div>
        <nav aria-label="Principal">
          <NavLink to="/" end><LayoutDashboard size={20} aria-hidden="true" />Dashboard</NavLink>
          <NavLink to="/agenda"><CalendarDays size={20} aria-hidden="true" />Agenda</NavLink>
          {admin && <NavLink to="/clientes"><Users size={20} aria-hidden="true" />Clientes</NavLink>}
        </nav>
        <div className="conta">
          {admin ? (
            <NavLink to="/administracao">
              <span className="avatar" aria-hidden="true">A</span>
              <span><b>Admin</b><small>Administração</small></span>
              <Settings size={18} aria-hidden="true" />
            </NavLink>
          ) : (
            <Link to="/entrar">
              <span className="avatar" aria-hidden="true"><LogIn size={18} /></span>
              <span><b>Administrador</b><small>Entrar</small></span>
            </Link>
          )}
        </div>
      </aside>
      <main><Outlet /></main>
    </div>
  )
}

export function Avisos() {
  const { avisos } = useSite()
  if (!avisos.length) return null
  return (
    <section className="avisos" aria-label="Avisos">
      {avisos.map((a) => (
        <article key={a.id}>
          <Megaphone size={20} aria-hidden="true" />
          <div><h2>{a.titulo}</h2><p>{a.texto}</p></div>
        </article>
      ))}
    </section>
  )
}
