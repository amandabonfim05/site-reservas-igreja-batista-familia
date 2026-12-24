import { Link } from 'react-router'
import { CalendarDays, Clock, DoorOpen, Hourglass, Lock, Sparkles, Users } from 'lucide-react'
import { useDados, useSite } from '../site'
import { curta, diaDe, iniciais, longa, periodo } from '../tempo'
import { Erro } from '../partes/basico'
import { Avisos } from '../partes/Moldura'

const ROTULO = { livre: 'Disponível', agendada: 'Agendada', em_breve: 'Em breve' }

function Cartao({ para, className, children }) {
  const { admin } = useSite()
  return admin ? <Link to={para} className={className + ' clicavel'}>{children}</Link> : <div className={className}>{children}</div>
}

export default function Dashboard() {
  const { agora } = useSite()
  const { dados: d, erro } = useDados('/painel', 15_000)
  return (
    <>
      <header className="topo painel">
        <img className="logo-celular" src="/simbolo.png" alt="Igreja Batista da Família" />
        <p className="ola"><Sparkles size={22} aria-hidden="true" />Boas-vindas!</p>
        <h1>Dashboard</h1>
        <p>{longa(diaDe(agora()))}</p>
      </header>
      <div className="conteudo sobreposto">
        <Erro erro={erro} />
        {d && (
          <>
            <div className="numeros">
              <Cartao para="/agenda?ver=semana&sala=todos" className="numero">
                <span className="simbolo azul"><CalendarDays aria-hidden="true" /></span>
                <h2>Salas agendadas</h2><b>{d.semana}</b><small>na semana, {d.semana_de.slice(8)}/{d.semana_de.slice(5, 7)} a {d.semana_ate.slice(8)}/{d.semana_ate.slice(5, 7)}</small>
              </Cartao>
              <Cartao para="/agenda?ver=semana&sala=todos" className="numero">
                <span className="simbolo grafite"><DoorOpen aria-hidden="true" /></span>
                <h2>Salas disponíveis</h2><b>{d.disponiveis}</b><small>sem reserva na semana, de {d.liberadas}</small>
              </Cartao>
              <Cartao para="/clientes" className="numero">
                <span className="simbolo dourado"><Users aria-hidden="true" /></span>
                <h2>Pessoas que agendaram</h2><b>{d.pessoas}</b><small>no total</small>
              </Cartao>
            </div>
            <div className="numeros menores">
              <Cartao para="/agenda?ver=dia" className="mini"><span><Clock size={20} aria-hidden="true" /></span><b>{d.ocupadas}</b><h2>Salas ocupadas agora</h2></Cartao>
              <Cartao para="/administracao#pedidos" className="mini"><span><Hourglass size={20} aria-hidden="true" /></span><b>{d.pendentes}</b><h2>Aguardando aprovação</h2></Cartao>
              <Cartao para="/administracao#salas" className="mini"><span><Lock size={20} aria-hidden="true" /></span><b>{d.bloqueadas}</b><h2>Salas em breve</h2></Cartao>
            </div>
            <Avisos />
            <div className="colunas">
              <section className="quadro">
                <header><h2>Agendamentos recentes</h2><p>Últimas reservas do sistema</p></header>
                {d.recentes.length === 0 && <p className="vazio">Nenhuma reserva ainda.</p>}
                <ul>
                  {d.recentes.map((r, i) => (
                    <li key={i}>
                      <span className="avatar" aria-hidden="true">{r.nome ? iniciais(r.nome) : <CalendarDays size={18} />}</span>
                      <div>
                        <b>{r.nome || r.sala}</b>
                        {r.nome && <span>{r.sala}</span>}
                        <small>{curta(diaDe(r.inicio))}, {periodo(r)}{r.datas > 1 && ` (${r.datas} datas)`}</small>
                      </div>
                      <span className={r.pendente ? 'etiqueta dourada' : 'etiqueta'}>{r.pendente ? 'Em análise' : 'Reservada'}</span>
                    </li>
                  ))}
                </ul>
              </section>
              <section className="quadro">
                <header><h2>Salas disponíveis</h2><p>Situação de cada sala nesta semana</p></header>
                <ul>{d.salas.filter((s) => s.situacao !== 'em_breve').map((s) => <LinhaSala key={s.id} s={s} />)}</ul>
                {d.bloqueadas > 0 && (
                  <details>
                    <summary>Em breve: {d.bloqueadas} {d.bloqueadas === 1 ? 'sala' : 'salas'}</summary>
                    <ul>{d.salas.filter((s) => s.situacao === 'em_breve').map((s) => <LinhaSala key={s.id} s={s} />)}</ul>
                  </details>
                )}
              </section>
            </div>
          </>
        )}
      </div>
    </>
  )
}

function LinhaSala({ s }) {
  return (
    <li>
      <div><b>{s.nome}</b><small>{s.detalhe}</small></div>
      <span className={'etiqueta ' + { livre: 'azul', agendada: 'escura', em_breve: 'cinza' }[s.situacao]}>{ROTULO[s.situacao]}</span>
    </li>
  )
}
