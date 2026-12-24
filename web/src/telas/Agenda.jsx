import { useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { ChevronLeft, ChevronRight, Plus, Send } from 'lucide-react'
import { useDados, useSite } from '../site'
import { curta, DIAS, diaDe, fimEmMinutos, formatar, GRUPOS, hhmm, horaDe, longa, minutos, nomeSala, semana, somarDias } from '../tempo'
import { Erro } from '../partes/basico'
import { Avisos } from '../partes/Moldura'
import ModalReserva from '../partes/ModalReserva'
import { EditarReserva, EnviarAgenda } from '../partes/ModaisAdmin'

const VISOES = { mes: 'Mês', semana: 'Semana', dia: 'Dia' }
const VARIAS = { todos: 'Todos os templos', antigo: 'Templo Antigo inteiro', novo: 'Templo Novo inteiro' }
const LINHA = 48

export default function Agenda() {
  const { salas, config, admin, agora } = useSite()
  const [busca, setBusca] = useSearchParams()
  const hoje = diaDe(agora())
  const ver = VISOES[busca.get('ver')] ? busca.get('ver') : 'semana'
  const dia = /^\d{4}-\d{2}-\d{2}$/.test(busca.get('dia') ?? '') && !isNaN(Date.parse(busca.get('dia'))) ? busca.get('dia') : hoje
  const padrao = salas.find((s) => s.liberada && s.predio !== 'salao')?.id ?? salas[0].id
  const pedida = salas.find((s) => s.id === Number(busca.get('sala')) && s.liberada)?.id
  const sala = VARIAS[busca.get('sala')] ? busca.get('sala') : ver === 'dia' ? 'todos' : (pedida ?? padrao)
  const varias = typeof sala === 'string'
  const vistas = salas.filter((s) => (varias ? sala === 'todos' || s.predio === sala : s.id === sala))
  const ultima = useRef(null)
  const [modal, setModal] = useState(null)

  const mudar = (novo) => setBusca({ ver, dia, sala: String(sala), ...novo }, { replace: true })
  const [de, ate] = useMemo(() => {
    if (ver === 'dia') return [dia, dia]
    if (ver === 'semana') { const d = somarDias(dia, -semana(dia)); return [d, somarDias(d, 6)] }
    const primeiro = dia.slice(0, 8) + '01'
    const d = somarDias(primeiro, -semana(primeiro))
    return [d, somarDias(d, 41)]
  }, [ver, dia])

  const { dados, erro, atualizado, buscar } = useDados(`/agenda?de=${de}&ate=${ate}&sala=${varias ? 0 : sala}`, 8000)
  const blocos = atualizado && dados ? dados.blocos.filter((b) => vistas.some((s) => s.id === b.sala)) : []

  function trocarVisao(v) {
    if (v === 'dia' && ver !== 'dia') { ultima.current = sala; return mudar({ ver: v, sala: varias ? sala : 'todos' }) }
    if (v !== 'dia' && ver === 'dia' && ultima.current && !VARIAS[ultima.current]) return mudar({ ver: v, sala: String(ultima.current) })
    mudar({ ver: v })
  }

  function andar(n) {
    if (ver === 'dia') return mudar({ dia: somarDias(dia, n) })
    if (ver === 'semana') return mudar({ dia: somarDias(dia, 7 * n) })
    const [a, m] = dia.split('-').map(Number)
    mudar({ dia: new Date(Date.UTC(a, m - 1 + n, 1)).toISOString().slice(0, 10) })
  }
  const titulo = ver === 'dia' ? formatar(dia, { day: 'numeric', month: 'long', year: 'numeric' }) : formatar(ver === 'semana' ? de : dia, { month: 'long', year: 'numeric' })

  function novo(s = varias ? (vistas.find((x) => x.liberada && x.predio !== 'salao')?.id ?? padrao) : sala, d = dia < hoje ? hoje : dia, h) {
    if (!h) {
      const m = Math.ceil((minutos(horaDe(agora())) + 1) / 30) * 30
      const daHoje = Math.max(config.abre, m)
      if (d === hoje && daHoje < config.fecha) h = hhmm(daHoje)
      else { h = hhmm(config.abre); if (d === hoje) d = somarDias(hoje, 1) }
    }
    setModal({ tipo: 'nova', sala: s, dia: d, ini: h })
  }
  const abrir = (b) => admin && b.id && setModal({ tipo: 'editar', bloco: b })

  const colunas = ver === 'dia'
    ? vistas.map((s) => ({ chave: s.id, sala: s.id, dia, fechada: !s.liberada, topo: <><b className="nome-sala">{nomeSala(s)}</b>{!s.liberada && <small>Em breve</small>}</> }))
    : Array.from({ length: 7 }, (_, i) => somarDias(de, i)).map((d) => ({
        chave: d, sala, dia: d, hoje: d === hoje,
        topo: <><span>{DIAS[semana(d)].slice(0, 3)}</span><b>{Number(d.slice(8))}</b></>,
      }))

  return (
    <>
      <header className="topo agenda">
        <div className="linha">
          <div><h1>Agenda</h1><p>{admin ? 'Gerencie todos os agendamentos' : 'Escolha um horário livre para reservar'}</p></div>
          <div className="acoes">
            {admin && <button className="botao vidro" onClick={() => setModal({ tipo: 'enviar' })}><Send size={18} aria-hidden="true" />Enviar agenda</button>}
            <button className="botao branco" onClick={() => novo()}><Plus size={18} aria-hidden="true" />Novo agendamento</button>
          </div>
        </div>
        <div className="linha">
          <div className="controles">
            <div className="periodo">
              <button onClick={() => andar(-1)} aria-label="Voltar"><ChevronLeft size={20} /></button>
              <span aria-live="polite">{titulo}</span>
              <button onClick={() => andar(1)} aria-label="Avançar"><ChevronRight size={20} /></button>
            </div>
            <button className="botao vidro" onClick={() => mudar({ dia: hoje })}>Hoje</button>
            <label className="qual-sala"><span className="so-leitor">O que mostrar</span>
              <select value={sala} onChange={(e) => mudar({ sala: e.target.value })}>
                {Object.entries(VARIAS).map(([v, nome]) => <option key={v} value={v}>{nome}</option>)}
                {ver !== 'dia' && GRUPOS.map(([p, nome]) => (
                  <optgroup key={p} label={nome}>
                    {salas.filter((s) => s.predio === p).map((s) => <option key={s.id} value={s.id} disabled={!s.liberada}>{nomeSala(s)}{s.liberada ? '' : ' (em breve)'}</option>)}
                  </optgroup>
                ))}
              </select>
            </label>
          </div>
          <div className="visoes" role="group" aria-label="Ver por">
            {Object.entries(VISOES).map(([v, nome]) => <button key={v} aria-pressed={ver === v} onClick={() => trocarVisao(v)}>{nome}</button>)}
          </div>
        </div>
      </header>
      <div className="conteudo">
        <Avisos />
        <Erro erro={erro} />
        <ul className="legenda">
          <li><i className="livre" />Livre</li><li><i className="ocupado" />Ocupado</li><li><i className="em_andamento" />Sendo agendado</li>
          {admin && <li><i className="pendente" />Aguardando aprovação</li>}
          <li><i className="culto" />Culto</li>
        </ul>
        {varias && vistas.every((s) => !s.liberada) && <p className="nota">As salas do Templo Novo ainda não estão liberadas para reserva.</p>}
        {ver === 'semana' && varias
          ? <Semana de={de} hoje={hoje} blocos={blocos} salas={salas} admin={admin} pronto={atualizado} podeReservar={vistas.some((s) => s.liberada)} aoReservar={(d) => novo(undefined, d)} aoAbrir={abrir} />
          : ver === 'mes'
          ? <Mes varias={varias} de={de} mes={dia.slice(0, 7)} hoje={hoje} blocos={blocos} config={config} aoEscolher={(d) => mudar({ ver: 'semana', dia: d })} />
          : <Grade colunas={colunas} blocos={blocos} config={config} agora={agora()} pronto={atualizado} aoEscolher={novo} aoAbrir={abrir} admin={admin} salas={salas} largura={ver === 'dia' ? 130 : 96} />}
      </div>
      {modal?.tipo === 'nova' && <ModalReserva inicial={modal} aoFechar={() => { setModal(null); buscar() }} />}
      {modal?.tipo === 'editar' && <EditarReserva bloco={modal.bloco} aoFechar={() => { setModal(null); buscar() }} />}
      {modal?.tipo === 'enviar' && <EnviarAgenda dia={dia} aoFechar={() => setModal(null)} />}
    </>
  )
}

function Grade({ colunas, blocos, config, agora, pronto, aoEscolher, aoAbrir, admin, salas, largura }) {
  const horas = []
  for (let m = config.abre; m < config.fecha; m += 30) horas.push(m)
  const estilo = { gridTemplateColumns: `72px repeat(${colunas.length}, minmax(${largura}px, 1fr))`, minWidth: 72 + colunas.length * largura }
  return (
    <div className="grade" tabIndex={0} role="region" aria-label="Horários" aria-busy={!pronto}>
      <div className="grade-topo" style={estilo}>
        <div />
        {colunas.map((c) => <div key={c.chave} className={c.hoje ? 'hoje' : ''}>{c.topo}</div>)}
      </div>
      <div className="grade-corpo" style={estilo}>
        <div className="horas">{horas.map((m) => <span key={m} style={{ height: LINHA }}>{hhmm(m)}</span>)}</div>
        {colunas.map((c) => {
          const daqui = blocos.filter((b) => b.sala === c.sala && diaDe(b.inicio) === c.dia)
          const onde = nomeSala(salas.find((s) => s.id === c.sala))
          return (
            <div key={c.chave} className="coluna">
              {horas.map((m) => {
                const passou = `${c.dia}T${hhmm(m)}` <= agora
                const tomado = daqui.some((b) => b.tipo !== 'em_andamento' && minutos(horaDe(b.inicio)) < m + 30 && fimEmMinutos(b.fim) > m)
                return passou || tomado || c.fechada || !pronto
                  ? <div key={m} className={passou || c.fechada ? 'casa passou' : 'casa'} style={{ height: LINHA }} />
                  : <button key={m} className="casa livre" style={{ height: LINHA }} onClick={() => aoEscolher(c.sala, c.dia, hhmm(m))} aria-label={`Reservar ${onde}, ${longa(c.dia)}, às ${hhmm(m)}`}><Plus size={16} aria-hidden="true" /></button>
              })}
              {daqui.map((b, i) => {
                const i0 = Math.max(config.abre, minutos(horaDe(b.inicio)))
                const f0 = Math.min(config.fecha, fimEmMinutos(b.fim))
                if (f0 <= i0) return null
                const Tag = admin && b.id ? 'button' : 'div'
                return (
                  <Tag key={i} className={'bloco ' + b.tipo} style={{ top: ((i0 - config.abre) / 30) * LINHA + 2, height: ((f0 - i0) / 30) * LINHA - 4 }} onClick={() => aoAbrir(b)}>
                    <b>{b.texto}</b><span>{horaDe(b.inicio)} às {horaDe(b.fim)}</span>
                  </Tag>
                )
              })}
            </div>
          )
        })}
      </div>
    </div>
  )
}

function Mes({ varias, de, mes, hoje, blocos, config, aoEscolher }) {
  const total = (config.fecha - config.abre) / 30
  return (
    <div className="mes">
      {DIAS.map((d) => <b key={d}>{d.slice(0, 3)}</b>)}
      {Array.from({ length: 42 }, (_, i) => somarDias(de, i)).map((d) => {
        let livres = 0
        const doDia = blocos.filter((b) => b.tipo !== 'em_andamento' && diaDe(b.inicio) === d)
        for (let m = config.abre; m < config.fecha; m += 30) if (!doDia.some((b) => minutos(horaDe(b.inicio)) < m + 30 && fimEmMinutos(b.fim) > m)) livres++
        const passou = d < hoje
        const reservas = doDia.filter((b) => b.tipo !== 'culto').length
        const texto = passou ? '' : varias ? (reservas ? `${reservas} ${reservas === 1 ? 'reserva' : 'reservas'}` : '') : livres === total ? 'Livre' : livres === 0 ? 'Lotado' : `${livres / 2} h livres`.replace('.', ',')
        return (
          <button key={d} disabled={passou} className={[d.startsWith(mes) ? '' : 'fora', d === hoje ? 'hoje' : '', varias ? (reservas ? 'parcial' : '') : livres === 0 ? 'cheio' : livres < total ? 'parcial' : ''].join(' ')} onClick={() => aoEscolher(d)} aria-label={`${longa(d)}${texto && ': ' + texto}`}>
            <span>{Number(d.slice(8))}</span><small>{texto}</small>
          </button>
        )
      })}
    </div>
  )
}

function Semana({ de, hoje, blocos, salas, admin, pronto, podeReservar, aoReservar, aoAbrir }) {
  return (
    <div className="lista-semana" tabIndex={0} role="region" aria-label="Reservas da semana" aria-busy={!pronto}>
      {Array.from({ length: 7 }, (_, i) => somarDias(de, i)).map((d) => {
        const doDia = blocos.filter((b) => diaDe(b.inicio) === d).sort((a, b) => a.inicio.localeCompare(b.inicio) || a.sala - b.sala)
        return (
          <section key={d} className={d === hoje ? 'hoje' : ''} aria-label={longa(d)}>
            <h2><span>{DIAS[semana(d)].slice(0, 3)}</span><b>{Number(d.slice(8))}</b></h2>
            {doDia.map((b, i) => {
              const Tag = admin && b.id ? 'button' : 'div'
              return (
                <Tag key={i} className={'bloco ' + b.tipo} onClick={() => aoAbrir(b)}>
                  <b>{horaDe(b.inicio)} às {horaDe(b.fim)}</b>
                  <span>{nomeSala(salas.find((s) => s.id === b.sala))}</span>
                  <span>{b.texto}</span>
                </Tag>
              )
            })}
            {pronto && doDia.length === 0 && <p>Sem reservas</p>}
            {podeReservar && d >= hoje && <button className="reservar" onClick={() => aoReservar(d)} aria-label={'Reservar em ' + curta(d)}><Plus size={16} aria-hidden="true" />Reservar</button>}
          </section>
        )
      })}
    </div>
  )
}
