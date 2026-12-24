import { useState } from 'react'
import { api } from '../api'
import { useSite } from '../site'
import { diaDe, GRUPOS, horaDe, longa, minutos, nomeSala, periodo, somarDias } from '../tempo'
import { Campo, Certo, Erro, Modal, useEnvio } from './basico'
import { EscolherSala, opcoesDeHora } from './ModalReserva'

export function EditarReserva({ bloco, aoFechar }) {
  const { salas, config } = useSite()
  const [sala, setSala] = useState(bloco.sala)
  const [dia, setDia] = useState(diaDe(bloco.inicio))
  const [ini, setIni] = useState(horaDe(bloco.inicio))
  const [fim, setFim] = useState(horaDe(bloco.fim))
  const [cancelando, setCancelando] = useState(false)
  const [feito, setFeito] = useState(null)
  const { enviando, erro, enviar } = useEnvio()
  const salvar = (forcar) => enviar(async () => {
    setFeito({ titulo: 'Reserva alterada', ...(await api('PUT', '/admin/ocorrencias/' + bloco.id, { sala, inicio: `${dia}T${ini}`, fim: `${dia}T${fim}`, forcar })) })
  })
  const cancelar = (todas) => enviar(async () => {
    setFeito({ titulo: 'Reserva cancelada', ...(await api('DELETE', `/admin/ocorrencias/${bloco.id}${todas ? '?todas=1' : ''}`)) })
  })
  if (feito) {
    return (
      <Modal titulo={feito.titulo} aoFechar={aoFechar}>
        {feito.avisada ? <Certo>{feito.mensagem}</Certo> : (
          <>
            <Erro erro={{ message: feito.mensagem }} />
            <a className="botao cheio" href={`mailto:${encodeURIComponent(feito.email)}?subject=${encodeURIComponent(feito.assunto)}&body=${encodeURIComponent(feito.texto)}`}>Avisar pelo meu e-mail</a>
          </>
        )}
        <button className="botao claro cheio" onClick={aoFechar}>Fechar</button>
      </Modal>
    )
  }
  return (
    <Modal titulo="Reserva" aoFechar={aoFechar}>
      <p className="escolha"><strong>{bloco.texto}</strong><br />{bloco.email}<br />{longa(diaDe(bloco.inicio))}, das {periodo(bloco)}{bloco.tipo === 'pendente' && <><br />Aguardando aprovação</>}</p>
      {cancelando ? (
        <>
          <p>Cancelar só esta data ou todas as próximas datas desta reserva? A pessoa será avisada por e-mail.</p>
          <Erro erro={erro} />
          <button className="botao perigo cheio" disabled={enviando} onClick={() => cancelar(false)}>Cancelar só esta data</button>
          <button className="botao perigo cheio" disabled={enviando} onClick={() => cancelar(true)}>Cancelar todas as próximas</button>
          <button className="botao claro cheio" onClick={() => setCancelando(false)}>Manter a reserva</button>
        </>
      ) : (
        <form onSubmit={(e) => { e.preventDefault(); salvar(false) }}>
          <Campo rotulo="Sala"><EscolherSala valor={sala} aoMudar={setSala} salas={salas} /></Campo>
          <Campo rotulo="Data"><input type="date" required value={dia} onChange={(e) => setDia(e.target.value)} /></Campo>
          <div className="dupla">
            <Campo rotulo="Início"><select value={ini} onChange={(e) => setIni(e.target.value)}>{opcoesDeHora(config.abre, config.fecha - 30).map((h) => <option key={h}>{h}</option>)}</select></Campo>
            <Campo rotulo="Fim"><select value={fim} onChange={(e) => setFim(e.target.value)}>{opcoesDeHora(config.abre + 30, config.fecha).map((h) => <option key={h}>{h}</option>)}</select></Campo>
          </div>
          <Erro erro={erro} />
          {erro?.tipo === 'bloqueio_fixo' && <button type="button" className="botao claro cheio" onClick={() => salvar(true)}>Mudar mesmo assim</button>}
          <button className="botao cheio" disabled={enviando || minutos(fim) === minutos(ini)}>{enviando ? 'Salvando e avisando…' : 'Salvar mudança'}</button>
          <button type="button" className="botao claro cheio" onClick={() => setCancelando(true)}>Cancelar reserva</button>
        </form>
      )}
    </Modal>
  )
}

export function EnviarAgenda({ dia, aoFechar }) {
  const { salas, email_ativo } = useSite()
  const [de, setDe] = useState(dia)
  const [ate, setAte] = useState(somarDias(dia, 6))
  const [todas, setTodas] = useState(true)
  const [quais, setQuais] = useState([])
  const [nomes, setNomes] = useState(false)
  const [email, setEmail] = useState('')
  const { enviando, erro, certo, enviar } = useEnvio()
  const pedir = (extra) => {
    if (!todas && !quais.length) throw new Error('Marque pelo menos uma sala.')
    return api('POST', '/admin/agenda', { de, ate, salas: todas ? [] : quais, nomes, ...extra })
  }
  const zap = () => {
    const aba = window.open('', '_blank')
    enviar(async () => {
      try {
        const { texto } = await pedir()
        const longo = encodeURIComponent(texto).length > 6000
        if (longo) await navigator.clipboard.writeText(texto)
        const url = 'https://wa.me/' + (longo ? '' : '?text=' + encodeURIComponent(texto))
        if (aba) { aba.opener = null; aba.location = longo ? 'https://web.whatsapp.com/' : url } else location.assign(url)
        return longo ? 'A agenda é longa, então o texto foi copiado. Cole na conversa do WhatsApp.' : 'Escolha o contato no WhatsApp para enviar.'
      } catch (e) {
        aba?.close()
        throw e
      }
    })
  }
  return (
    <Modal titulo="Enviar agenda" aoFechar={aoFechar} largo>
      <div className="dupla">
        <Campo rotulo="De"><input type="date" value={de} onChange={(e) => setDe(e.target.value)} /></Campo>
        <Campo rotulo="Até"><input type="date" value={ate} min={de} onChange={(e) => setAte(e.target.value)} /></Campo>
      </div>
      <label className="marcar"><input type="radio" name="quais" checked={todas} onChange={() => setTodas(true)} />Todas as salas</label>
      <label className="marcar"><input type="radio" name="quais" checked={!todas} onChange={() => setTodas(false)} />Só as salas que eu escolher</label>
      {!todas && (
        <div className="escolhas">
          {GRUPOS.map(([p, nome]) => (
            <fieldset key={p}>
              <legend>{nome}</legend>
              {salas.filter((s) => s.predio === p).map((s) => (
                <label key={s.id} className="marcar"><input type="checkbox" aria-label={nomeSala(s)} checked={quais.includes(s.id)} onChange={(e) => setQuais(e.target.checked ? [...quais, s.id] : quais.filter((x) => x !== s.id))} />{s.nome}</label>
              ))}
            </fieldset>
          ))}
        </div>
      )}
      <label className="marcar"><input type="checkbox" checked={nomes} onChange={(e) => setNomes(e.target.checked)} />Mostrar o nome de quem reservou</label>
      <Erro erro={erro} />
      {certo && <Certo>{certo}</Certo>}
      <div className="acoes">
        <button className="botao" disabled={enviando} onClick={zap}>Enviar por WhatsApp</button>
        <button className="botao claro" disabled={enviando} onClick={() => enviar(async () => { await navigator.clipboard.writeText((await pedir()).texto); return 'Texto copiado.' })}>Copiar texto</button>
      </div>
      <form className="junto" onSubmit={(e) => { e.preventDefault(); enviar(async () => (await pedir({ email })).mensagem) }}>
        <Campo rotulo="Enviar por e-mail" dica={email_ativo ? undefined : 'Disponível depois que o e-mail do site for configurado.'}><input type="email" required placeholder="nome@exemplo.com" value={email} disabled={!email_ativo} onChange={(e) => setEmail(e.target.value)} /></Campo>
        <button className="botao" disabled={enviando || !email_ativo}>Enviar</button>
      </form>
    </Modal>
  )
}

