import { useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { Clock, Users } from 'lucide-react'
import { api } from '../api'
import { useSite } from '../site'
import { diaDe, GRUPOS, hhmm, longa, minutos, nomeSala, periodo, somarDias, somarMeses } from '../tempo'
import { Campo, Certo, Erro, Modal, useEnvio } from './basico'
import { Compartilhar } from './compartilhar'

const tempo = (s) => (s >= 60 ? `${Math.floor(s / 60)} min${s % 60 ? ` e ${s % 60} s` : ''}` : `${s} s`)

export function EscolherSala({ valor, aoMudar, salas }) {
  return (
    <select value={valor} onChange={(e) => aoMudar(Number(e.target.value))}>
      {GRUPOS.map(([predio, nome]) => (
        <optgroup key={predio} label={nome}>
          {salas.filter((s) => s.predio === predio).map((s) => (
            <option key={s.id} value={s.id} disabled={!s.liberada}>{nomeSala(s)}{s.liberada ? '' : ' (em breve)'}</option>
          ))}
        </optgroup>
      ))}
    </select>
  )
}

export function opcoesDeHora(de, ate) {
  const l = []
  for (let m = de; m <= ate; m += 30) l.push(hhmm(m))
  return l
}

export default function ModalReserva({ inicial, aoFechar }) {
  const { salas, config, agora, admin } = useSite()
  const [sala, setSala] = useState(inicial.sala)
  const [dia, setDia] = useState(inicial.dia)
  const [ini, setIni] = useState(inicial.ini)
  const [fim, setFim] = useState(hhmm(Math.min(minutos(inicial.ini) + 60, config.fecha)))
  const [lugar, setLugar] = useState(null)
  const [pronto, setPronto] = useState(null)
  const [forcar, setForcar] = useState(false)
  const { enviando, erro, enviar, setErro } = useEnvio()
  const token = useRef(null)

  const nome = nomeSala(salas.find((s) => s.id === sala))
  const escolhido = { inicio: `${dia}T${ini}`, fim: `${dia}T${fim}` }

  const sair = () => {
    if (token.current) navigator.sendBeacon(`/api/fila/${token.current}/sair`)
    token.current = null
  }
  useEffect(() => {
    window.addEventListener('pagehide', sair)
    return () => {
      window.removeEventListener('pagehide', sair)
      sair()
    }
  }, [])

  function receber(l) {
    token.current = l.estado === 'vez' || l.estado === 'aguardando' ? l.token : null
    setLugar({ ...l, ateLocal: Date.now() + l.restante * 1000 })
  }

  const entrar = (comForca = false) => enviar(async () => {
    setForcar(comForca)
    receber(await api('POST', '/fila', { sala, ...escolhido, forcar: comForca }))
  })

  const estado = lugar?.estado
  useEffect(() => {
    if (pronto || (estado !== 'aguardando' && estado !== 'vez')) return
    let vivo = true
    const t = setInterval(async () => {
      if (!token.current) return
      try {
        const l = await api('GET', '/fila/' + token.current)
        if (vivo && l.estado !== 'concluida') receber(l)
      } catch (e) {
        if (vivo && e.tipo === 'fila') { token.current = null; setLugar({ estado: 'saiu', mensagem: e.message }) }
      }
    }, estado === 'vez' ? 4000 : 2000)
    return () => { vivo = false; clearInterval(t) }
  }, [estado, pronto])

  useEffect(() => {
    if (estado !== 'vez') return
    const antes = document.title
    document.title = 'É a sua vez! | Reservas'
    return () => { document.title = antes }
  }, [estado])

  function voltar() {
    sair()
    setLugar(null)
    setErro(null)
  }

  const inicios = opcoesDeHora(config.abre, config.fecha - 30)
  const fins = opcoesDeHora(minutos(ini) + 30, config.fecha)

  if (pronto) {
    const pendente = pronto.reserva.status === 'pendente'
    const datas = pronto.reserva.ocorrencias
    return (
      <Modal titulo={pendente ? 'Pedido enviado' : 'Sala reservada'} aoFechar={() => aoFechar(true)}>
        <Certo>{pronto.mensagem}</Certo>
        <dl className="resumo">
          <dt>Nome</dt><dd>{pronto.reserva.nome}</dd>
          <dt>Sala</dt><dd>{datas[0].sala}</dd>
          <dt>Horário</dt><dd>{longa(diaDe(datas[0].inicio))}, das {periodo(datas[0])}{datas.length > 1 && ` (mais ${datas.length - 1} ${datas.length === 2 ? 'data' : 'datas'})`}</dd>
          <dt>Código</dt><dd>{pronto.reserva.codigo}</dd>
        </dl>
        <Compartilhar reserva={pronto.reserva} />
        <p className="nota"><Link to={'/reserva/' + pronto.token}>Ver ou cancelar minha reserva</Link>. Guarde este link: ele é só seu.</p>
      </Modal>
    )
  }

  if (!lugar) {
    return (
      <Modal titulo="Novo agendamento" aoFechar={() => aoFechar(false)}>
        <form onSubmit={(e) => { e.preventDefault(); entrar() }}>
          <Campo rotulo="Sala"><EscolherSala valor={sala} aoMudar={setSala} salas={salas} /></Campo>
          <Campo rotulo="Data"><input type="date" required min={diaDe(agora())} max={somarMeses(diaDe(agora()), 12)} value={dia} onChange={(e) => setDia(e.target.value)} /></Campo>
          <div className="dupla">
            <Campo rotulo="Início">
              <select value={ini} onChange={(e) => { setIni(e.target.value); if (minutos(fim) <= minutos(e.target.value)) setFim(hhmm(Math.min(minutos(e.target.value) + 60, config.fecha))) }}>
                {inicios.map((h) => <option key={h}>{h}</option>)}
              </select>
            </Campo>
            <Campo rotulo="Fim">
              <select value={fim} onChange={(e) => setFim(e.target.value)}>{fins.map((h) => <option key={h}>{h}</option>)}</select>
            </Campo>
          </div>
          {!admin && minutos(fim) > config.limite && <p className="nota">Depois das {hhmm(config.limite)}, a reserva precisa da aprovação da igreja, que responde em até 7 dias.</p>}
          <Erro erro={erro} />
          {erro?.tipo === 'bloqueio_fixo' && admin && <button type="button" className="botao claro" onClick={() => entrar(true)}>Reservar mesmo assim</button>}
          <button className="botao cheio" disabled={enviando}>{enviando ? 'Verificando…' : 'Continuar'}</button>
          <p className="nota">Ao continuar, o horário fica guardado para você por 1 minuto.</p>
        </form>
      </Modal>
    )
  }

  const resumo = <p className="escolha"><strong>{nome}</strong><br />{longa(dia)}, das {ini} às {fim}</p>

  if (lugar.estado === 'aguardando') {
    return (
      <Modal titulo="Você está na fila" aoFechar={() => aoFechar(false)}>
        {resumo}
        <div className="fila" role="status">
          <Users size={28} aria-hidden="true" />
          <p>{lugar.mensagem}</p>
          <strong>Você é a {lugar.posicao}ª pessoa da fila</strong>
          <span>Espera de até {tempo(lugar.espera)}</span>
        </div>
        <p className="nota">Deixe esta página aberta para não perder o lugar.</p>
        <button className="botao claro cheio" onClick={voltar}>Sair da fila e escolher outro horário</button>
      </Modal>
    )
  }

  if (lugar.estado !== 'vez') {
    return (
      <Modal titulo={lugar.estado === 'ocupado' ? 'Horário já reservado' : 'Seu tempo acabou'} aoFechar={() => aoFechar(lugar.estado === 'ocupado')}>
        {resumo}
        <Erro erro={{ message: lugar.mensagem }} />
        {erro && <Erro erro={erro} />}
        {lugar.estado !== 'ocupado' && <button className="botao cheio" onClick={() => entrar(forcar)} disabled={enviando}>Tentar este horário de novo</button>}
        <button className="botao claro cheio" onClick={voltar}>Escolher outro horário</button>
      </Modal>
    )
  }

  return (
    <Modal titulo="Conclua sua reserva" aoFechar={() => aoFechar(false)}>
      <Contagem ate={lugar.ateLocal} />
      {resumo}
      <Dados
        dia={dia} tarde={minutos(fim) > config.limite} admin={admin} erro={erro} enviando={enviando}
        aoEnviar={(d) => enviar(async () => {
          try {
            const r = await api('POST', '/reservas', { fila: lugar.token, forcar, ...d })
            token.current = null
            setPronto(r)
          } catch (e) {
            if (e.tipo?.startsWith('fila_')) { receber({ ...lugar, restante: 0, estado: e.tipo.slice(5), mensagem: e.message }); return }
            throw e
          }
        })}
      />
    </Modal>
  )
}

function Contagem({ ate }) {
  const [, tique] = useState(0)
  useEffect(() => {
    const t = setInterval(() => tique((n) => n + 1), 250)
    return () => clearInterval(t)
  }, [])
  const s = Math.max(0, Math.ceil((ate - Date.now()) / 1000))
  return (
    <div className={s <= 15 ? 'contagem urgente' : 'contagem'}>
      <div><Clock size={18} aria-hidden="true" /><span>Tempo para concluir</span><strong role="timer">{s} s</strong></div>
      <progress max="60" value={s} aria-label="Tempo restante" />
      <span className="so-leitor" role="status">{s <= 15 ? 'Faltam menos de 15 segundos.' : 'É a sua vez. Você tem até 1 minuto para concluir.'}</span>
    </div>
  )
}

function Dados({ dia, tarde, admin, erro, enviando, aoEnviar }) {
  const [nome, setNome] = useState('')
  const [email, setEmail] = useState('')
  const [repete, setRepete] = useState(false)
  const [ate, setAte] = useState(somarDias(dia, 28))
  const quantas = useMemo(() => {
    if (!repete || !ate) return 0
    let n = 0
    for (let d = dia; d <= ate && n < 60; d = somarDias(d, 7)) n++
    return n
  }, [repete, ate, dia])
  const mandar = (extra) => aoEnviar({ nome, email, ate: repete ? ate : '', ...extra })
  const pedido = repete || (tarde && !admin)
  const ocupadas = erro?.tipo === 'datas_ocupadas' ? erro.dados : null
  return (
    <form onSubmit={(e) => { e.preventDefault(); mandar({}) }}>
      <Campo rotulo="Nome completo"><input autoFocus required minLength={3} maxLength={80} autoComplete="name" value={nome} onChange={(e) => setNome(e.target.value)} /></Campo>
      <Campo rotulo="E-mail" dica="Usamos seu nome e e-mail só para esta reserva."><input type="email" required maxLength={200} autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} /></Campo>
      <label className="marcar"><input type="checkbox" checked={repete} onChange={(e) => setRepete(e.target.checked)} />Repetir toda semana neste horário</label>
      {repete && (
        <Campo rotulo="Repetir até" dica={quantas > 1 ? `${quantas} datas. O limite é de 6 meses.` : 'Escolha pelo menos uma semana depois.'}>
          <input type="date" required min={somarDias(dia, 7)} max={somarMeses(dia, 6)} value={ate} onChange={(e) => setAte(e.target.value)} />
        </Campo>
      )}
      {pedido && <p className="nota">Esta reserva precisa da aprovação da igreja, em até {tarde ? 7 : 2} dias. O horário fica guardado enquanto isso.</p>}
      <Erro erro={erro} />
      {ocupadas && (
        <>
          <p className="nota">Ocupadas: {ocupadas.ocupadas.join(', ')}.</p>
          <button type="button" className="botao claro cheio" disabled={enviando} onClick={() => mandar({ so_livres: true })}>Pedir só as datas livres ({ocupadas.livres})</button>
        </>
      )}
      <button className="botao cheio" disabled={enviando}>{enviando ? 'Salvando…' : pedido ? 'Enviar pedido' : 'Reservar sala'}</button>
    </form>
  )
}

