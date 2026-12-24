import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { LogOut } from 'lucide-react'
import { api } from '../api'
import { useDados, useSite } from '../site'
import { curta, DIAS, diaDe, GRUPOS, hhmm, horaDe, longa, minutos, periodo } from '../tempo'
import { Campo, Certo, Erro, Modal, useEnvio } from '../partes/basico'
import { EscolherSala, opcoesDeHora } from '../partes/ModalReserva'

function Bloco({ id, titulo, texto, children }) {
  return (
    <section id={id} className="quadro admin">
      <header><h2>{titulo}</h2>{texto && <p>{texto}</p>}</header>
      <div className="corpo">{children}</div>
    </section>
  )
}

export default function Administracao() {
  const { admin, recarregar, email_ativo } = useSite()
  const { hash } = useLocation()
  const ir = useNavigate()
  useEffect(() => { if (hash) document.getElementById(hash.slice(1))?.scrollIntoView() }, [hash])
  return (
    <>
      <header className="topo agenda">
        <div className="linha">
          <div><h1>Administração</h1><p>{admin.email}</p></div>
          <button className="botao vidro" onClick={async () => { await api('POST', '/admin/sair').catch(() => {}); ir('/'); recarregar() }}><LogOut size={18} aria-hidden="true" />Sair</button>
        </div>
      </header>
      <div className="conteudo administracao">
        {!email_ativo && <Erro erro={{ message: 'O envio de e-mails ainda está desligado, então ninguém recebe confirmações nem avisos. No Terminal, na pasta do projeto, rode: go run . configurar-email' }} />}
        <Pedidos />
        <Salas />
        <AvisosAdmin />
        <Horarios />
        <Bloqueios />
        <Admins />
        <Erros />
      </div>
    </>
  )
}

function Pedidos() {
  const { dados, erro, buscar } = useDados('/admin/pedidos', 20_000)
  const [recusando, setRecusando] = useState(null)
  const [motivo, setMotivo] = useState('')
  const envio = useEnvio()
  const responder = (id, aprovar) => envio.enviar(async () => {
    await api('POST', '/admin/pedidos/' + id, { aprovar, motivo: aprovar ? '' : motivo })
    setRecusando(null)
    setMotivo('')
    await buscar()
    return aprovar ? 'Pedido aprovado.' : 'Pedido recusado. O horário voltou a ficar livre.'
  })
  return (
    <Bloco id="pedidos" titulo="Pedidos para aprovar" texto="Reservas semanais e reservas à noite. Sem resposta no prazo, o horário volta a ficar livre.">
      <Erro erro={erro ?? envio.erro} />
      {envio.certo && <Certo>{envio.certo}</Certo>}
      {dados?.length === 0 && <p className="vazio">Nenhum pedido esperando resposta.</p>}
      <ul className="lista">
        {dados?.map((p) => {
          const o = p.ocorrencias[0]
          return (
            <li key={p.id}>
              <div>
                <b>{p.nome}</b><span>{p.email}</span>
                <span>{o.sala}: {longa(diaDe(o.inicio))}, das {periodo(o)}</span>
                {p.ocorrencias.length > 1 && <details><summary>{p.ocorrencias.length} datas no total</summary>{p.ocorrencias.map((x) => <span key={x.id}>{curta(diaDe(x.inicio))}, {periodo(x)}, {x.sala}</span>)}</details>}
                <small>Responder até {curta(diaDe(p.expira_em))} às {horaDe(p.expira_em)}</small>
              </div>
              <div className="acoes">
                <button className="botao" disabled={envio.enviando} onClick={() => responder(p.id, true)}>Aprovar</button>
                <button className="botao claro" disabled={envio.enviando} onClick={() => setRecusando(p)}>Recusar</button>
              </div>
            </li>
          )
        })}
      </ul>
      {recusando && (
        <Modal titulo={'Recusar pedido de ' + recusando.nome} aoFechar={() => setRecusando(null)}>
          <Campo rotulo="Motivo (opcional)" dica="A pessoa recebe este texto."><textarea rows={3} maxLength={300} value={motivo} onChange={(e) => setMotivo(e.target.value)} /></Campo>
          <button className="botao perigo cheio" disabled={envio.enviando} onClick={() => responder(recusando.id, false)}>Recusar pedido</button>
        </Modal>
      )}
    </Bloco>
  )
}

function Salas() {
  const { salas, recarregar } = useSite()
  const [confirmar, setConfirmar] = useState(null)
  const envio = useEnvio()
  const mudar = (s, novo) => envio.enviar(async () => {
    try {
      await api('PUT', '/admin/salas/' + s.id, { nome: s.nome, liberada: s.liberada, ...novo })
    } catch (e) {
      if (e.tipo !== 'confirmar') throw e
      setConfirmar({ s, novo, texto: e.message, lista: e.dados })
      return
    }
    setConfirmar(null)
    await recarregar()
    return 'Sala atualizada.'
  })
  return (
    <Bloco id="salas" titulo="Salas" texto="Salas bloqueadas aparecem como “Em breve” e não podem ser reservadas.">
      <Erro erro={envio.erro} />
      {envio.certo && <Certo>{envio.certo}</Certo>}
      {GRUPOS.map(([p, nome]) => {
        const daqui = salas.filter((s) => s.predio === p)
        return (
          <div key={p} className="predio">
            <h3>{nome}{daqui.length > 1 && daqui.some((s) => !s.liberada) && <button className="botao claro" onClick={() => envio.enviar(async () => { await api('POST', `/admin/predios/${p}/liberar`); await recarregar(); return `Todas as salas do ${nome} foram liberadas.` })}>Liberar todas</button>}</h3>
            {daqui.map((s) => <LinhaSala key={s.id + s.nome} s={s} predio={nome} mudar={mudar} ocupado={envio.enviando} />)}
          </div>
        )
      })}
      {confirmar && (
        <Modal titulo="Bloquear mesmo assim?" aoFechar={() => setConfirmar(null)}>
          <p>{confirmar.texto}</p>
          <ul className="simples">{confirmar.lista.map((x) => <li key={x}>{x}</li>)}</ul>
          <button className="botao perigo cheio" onClick={() => mudar(confirmar.s, { ...confirmar.novo, confirmar: true })}>Bloquear a sala</button>
        </Modal>
      )}
    </Bloco>
  )
}

function LinhaSala({ s, predio, mudar, ocupado }) {
  const [nome, setNome] = useState(s.nome)
  return (
    <form className="sala" onSubmit={(e) => { e.preventDefault(); mudar(s, { nome }) }}>
      <input aria-label={`Nome da ${s.nome}, ${predio}`} value={nome} maxLength={50} required onChange={(e) => setNome(e.target.value)} />
      {nome !== s.nome && <button className="botao" disabled={ocupado}>Salvar nome</button>}
      <span className={'etiqueta ' + (s.liberada ? 'azul' : 'cinza')}>{s.liberada ? 'Liberada' : 'Bloqueada'}</span>
      <button type="button" className="botao claro" disabled={ocupado} onClick={() => mudar(s, { liberada: !s.liberada })}>{s.liberada ? 'Bloquear' : 'Liberar'}</button>
    </form>
  )
}

function AvisosAdmin() {
  const { avisos, recarregar } = useSite()
  const vazio = { titulo: '', texto: '', ate: '' }
  const [f, setF] = useState(vazio)
  const envio = useEnvio()
  return (
    <Bloco id="avisos" titulo="Avisos" texto="Aparecem para todos no Dashboard e na Agenda.">
      <form onSubmit={(e) => { e.preventDefault(); envio.enviar(async () => { await api('POST', '/admin/avisos', f); setF(vazio); await recarregar(); return 'Aviso publicado.' }) }}>
        <div className="dupla">
          <Campo rotulo="Título"><input required maxLength={80} value={f.titulo} onChange={(e) => setF({ ...f, titulo: e.target.value })} /></Campo>
          <Campo rotulo="Mostrar até (opcional)"><input type="date" value={f.ate} onChange={(e) => setF({ ...f, ate: e.target.value })} /></Campo>
        </div>
        <Campo rotulo="Texto"><textarea required rows={3} maxLength={600} value={f.texto} onChange={(e) => setF({ ...f, texto: e.target.value })} /></Campo>
        <Erro erro={envio.erro} />
        {envio.certo && <Certo>{envio.certo}</Certo>}
        <button className="botao" disabled={envio.enviando}>Publicar aviso</button>
      </form>
      <ul className="lista">
        {avisos.map((a) => (
          <li key={a.id}><div><b>{a.titulo}</b><span>{a.texto}</span>{a.ate && <small>Até {curta(a.ate)}</small>}</div>
            <button className="botao claro" onClick={() => envio.enviar(async () => { await api('DELETE', '/admin/avisos/' + a.id); await recarregar(); return 'Aviso apagado.' })}>Apagar</button></li>
        ))}
      </ul>
    </Bloco>
  )
}

function Horarios() {
  const { config, recarregar } = useSite()
  const [c, setC] = useState(config)
  const envio = useEnvio()
  const horas = opcoesDeHora(0, 1410).concat('24:00')
  const Escolha = ({ campo, rotulo }) => (
    <Campo rotulo={rotulo}><select value={c[campo] === 1440 ? '24:00' : hhmm(c[campo])} onChange={(e) => setC({ ...c, [campo]: minutos(e.target.value) })}>{horas.map((h) => <option key={h}>{h}</option>)}</select></Campo>
  )
  return (
    <Bloco id="horarios" titulo="Horário de funcionamento">
      <form onSubmit={(e) => { e.preventDefault(); envio.enviar(async () => { await api('PUT', '/admin/config', c); await recarregar(); return 'Horário salvo.' }) }}>
        <div className="tripla">{Escolha({ campo: 'abre', rotulo: 'Abre' })}{Escolha({ campo: 'fecha', rotulo: 'Fecha' })}{Escolha({ campo: 'limite', rotulo: 'Precisa de aprovação depois das' })}</div>
        <Erro erro={envio.erro} />
        {envio.certo && <Certo>{envio.certo}</Certo>}
        <button className="botao" disabled={envio.enviando}>Salvar horário</button>
      </form>
    </Bloco>
  )
}

function Bloqueios() {
  const { salas } = useSite()
  const { dados, erro, buscar } = useDados('/admin/bloqueios')
  const [f, setF] = useState({ sala: salas[0].id, dia: 0, inicio: '19:00', fim: '21:00', motivo: '' })
  const envio = useEnvio()
  const horas = opcoesDeHora(0, 1410)
  return (
    <Bloco id="bloqueios" titulo="Horários fixos da igreja" texto="Cultos e outros eventos semanais. Nesses horários, a sala não pode ser reservada.">
      <Erro erro={erro ?? envio.erro} />
      {envio.certo && <Certo>{envio.certo}</Certo>}
      <ul className="lista">
        {dados?.map((b) => (
          <li key={b.id}><div><b>{b.motivo}</b><span>{b.sala}: {DIAS[b.dia].toLowerCase()}, das {hhmm(b.inicio)} às {hhmm(b.fim)}</span></div>
            <button className="botao claro" onClick={() => envio.enviar(async () => { await api('DELETE', '/admin/bloqueios/' + b.id); await buscar(); return 'Horário fixo removido.' })}>Remover</button></li>
        ))}
      </ul>
      <form onSubmit={(e) => { e.preventDefault(); envio.enviar(async () => { await api('POST', '/admin/bloqueios', { ...f, inicio: minutos(f.inicio), fim: minutos(f.fim) }); setF({ ...f, motivo: '' }); await buscar(); return 'Horário fixo criado.' }) }}>
        <div className="dupla">
          <Campo rotulo="Motivo"><input required maxLength={80} placeholder="Ensaio do louvor" value={f.motivo} onChange={(e) => setF({ ...f, motivo: e.target.value })} /></Campo>
          <Campo rotulo="Sala"><EscolherSala valor={f.sala} aoMudar={(sala) => setF({ ...f, sala })} salas={salas.map((s) => ({ ...s, liberada: true }))} /></Campo>
        </div>
        <div className="tripla">
          <Campo rotulo="Dia"><select value={f.dia} onChange={(e) => setF({ ...f, dia: Number(e.target.value) })}>{DIAS.map((d, i) => <option key={d} value={i}>{d}</option>)}</select></Campo>
          <Campo rotulo="Início"><select value={f.inicio} onChange={(e) => setF({ ...f, inicio: e.target.value })}>{horas.map((h) => <option key={h}>{h}</option>)}</select></Campo>
          <Campo rotulo="Fim"><select value={f.fim} onChange={(e) => setF({ ...f, fim: e.target.value })}>{horas.map((h) => <option key={h}>{h}</option>)}</select></Campo>
        </div>
        <button className="botao" disabled={envio.enviando}>Adicionar horário fixo</button>
      </form>
    </Bloco>
  )
}

function Admins() {
  const { admin } = useSite()
  const { dados, erro, buscar } = useDados('/admin/admins')
  const [email, setEmail] = useState('')
  const [link, setLink] = useState('')
  const [remover, setRemover] = useState(null)
  const envio = useEnvio()
  return (
    <Bloco id="admins" titulo="Administradores" texto="O sistema aceita 2 administradores.">
      <Erro erro={erro ?? envio.erro} />
      {envio.certo && <Certo>{envio.certo}{link && <code>{link}</code>}</Certo>}
      <ul className="lista">
        {dados?.map((a) => (
          <li key={a.id}><div><b>{a.email}</b><small>{a.ativo ? 'Ativo' : 'Ainda não criou a senha'}</small></div>
            {a.email !== admin.email && <button className="botao claro" onClick={() => setRemover(a)}>Remover</button>}</li>
        ))}
      </ul>
      {dados && (dados.length < 2 || dados.some((a) => !a.ativo)) && (
        <form className="junto" onSubmit={(e) => { e.preventDefault(); envio.enviar(async () => { const r = await api('POST', '/admin/admins', { email }); setLink(r.link ?? ''); setEmail(''); await buscar(); return r.mensagem }) }}>
          <Campo rotulo="Convidar por e-mail"><input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} /></Campo>
          <button className="botao" disabled={envio.enviando}>Convidar</button>
        </form>
      )}
      {remover && (
        <Modal titulo="Remover administrador?" aoFechar={() => setRemover(null)}>
          <p>{remover.email} perde o acesso na hora.</p>
          <button className="botao perigo cheio" onClick={() => envio.enviar(async () => { await api('DELETE', '/admin/admins/' + remover.id); setLink(''); setRemover(null); await buscar(); return 'Administrador removido.' })}>Remover</button>
        </Modal>
      )}
    </Bloco>
  )
}

function Erros() {
  const { dados, erro, buscar } = useDados('/admin/erros')
  return (
    <Bloco id="erros" titulo="Registro de erros" texto="Os mesmos registros da pasta log. “Aviso” é quando o site recusou algo e explicou o motivo; “Erro” é falha do sistema.">
      <Erro erro={erro} />
      <button className="botao claro" onClick={buscar}>Atualizar</button>
      {dados?.length === 0 && <p className="vazio">Nenhum erro registrado.</p>}
      <div className="tabela" tabIndex={0} role="region" aria-label="Registro de erros">
        {dados?.length > 0 && (
          <table>
            <thead><tr><th>Quando</th><th>Tipo</th><th>Código</th><th>Onde</th><th>O que houve</th></tr></thead>
            <tbody>{dados.map((e) => <tr key={e.codigo + e.quando}><td>{new Date(e.quando).toLocaleString('pt-BR', { timeZone: 'America/Bahia', dateStyle: 'short', timeStyle: 'medium' })}</td><td>{e.nivel === 'ERRO' ? 'Erro' : 'Aviso'}</td><td>{e.codigo}</td><td>{e.onde}</td><td>{e.detalhe}</td></tr>)}</tbody>
          </table>
        )}
      </div>
    </Bloco>
  )
}
