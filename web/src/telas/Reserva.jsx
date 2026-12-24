import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { api } from '../api'
import { useDados, useSite } from '../site'
import logo from '../logo.png'
import { curta, diaDe, horaDe, longa, periodo } from '../tempo'
import { Erro, useEnvio } from '../partes/basico'
import { Compartilhar } from '../partes/compartilhar'

const SITUACAO = {
  confirmado: ['Confirmada', 'azul'],
  pendente: ['Aguardando aprovação', 'dourada'],
  recusado: ['Não aprovada', 'cinza'],
  expirado: ['Prazo vencido', 'cinza'],
  cancelado: ['Cancelada', 'cinza'],
}

export default function Reserva({ minha }) {
  const { token, codigo } = useParams()
  const { agora } = useSite()
  const { dados: p, erro, buscar } = useDados(minha ? '/minha-reserva/' + token : '/comprovante/' + codigo)
  const [confirmar, setConfirmar] = useState(null)
  const envio = useEnvio()
  const futuras = p?.ocorrencias.filter((o) => o.ativa && o.inicio.slice(0, 16) > agora()) ?? []
  const viva = p && ['confirmado', 'pendente'].includes(p.status)
  const cancelar = () => envio.enviar(async () => {
    await api('POST', `/minha-reserva/${token}/cancelar`, { ocorrencia: confirmar.id ?? 0 })
    setConfirmar(null)
    await buscar()
  })
  return (
    <main className="folha">
      <section>
        <header><img src={logo} alt="Igreja Batista da Família" /><h1>{minha ? 'Minha reserva' : 'Comprovante de reserva'}</h1></header>
        <div>
          <Erro erro={erro} />
          {p && (
            <>
              <span className={'etiqueta ' + SITUACAO[p.status][1]}>{SITUACAO[p.status][0]}</span>
              {p.status === 'pendente' && p.expira_em && <p className="nota">A igreja tem até {curta(diaDe(p.expira_em))} às {horaDe(p.expira_em)} para responder. O horário fica guardado até lá.</p>}
              {p.motivo && <p className="nota">Mensagem da igreja: {p.motivo}</p>}
              <dl className="resumo"><dt>Nome</dt><dd>{p.nome}</dd><dt>Código</dt><dd>{p.codigo}</dd></dl>
              <ul className="datas">
                {p.ocorrencias.map((o) => (
                  <li key={o.id} className={o.ativa ? '' : 'riscada'}>
                    <div><b>{o.sala}</b><span>{longa(diaDe(o.inicio))}, das {periodo(o)}</span>{!o.ativa && viva && <small>Cancelada</small>}</div>
                    {minha && p.ocorrencias.length > 1 && futuras.includes(o) && <button className="botao claro" onClick={() => setConfirmar(o)}>Cancelar</button>}
                  </li>
                ))}
              </ul>
              <Compartilhar reserva={p} />
              <Erro erro={envio.erro} />
              {minha && futuras.length > 0 && (confirmar ? (
                <div className="confirmar">
                  <p>{confirmar.id ? `Cancelar a reserva de ${curta(diaDe(confirmar.inicio))}?` : futuras.length > 1 ? `Cancelar as ${futuras.length} próximas datas?` : 'Cancelar esta reserva?'} O horário volta a ficar livre para outras pessoas.</p>
                  <div className="acoes"><button className="botao perigo" disabled={envio.enviando} onClick={cancelar}>Sim, cancelar</button><button className="botao claro" onClick={() => setConfirmar(null)}>Manter</button></div>
                </div>
              ) : (
                <button className="botao claro cheio" onClick={() => setConfirmar({})}>{futuras.length > 1 ? 'Cancelar todas as próximas datas' : 'Cancelar reserva'}</button>
              ))}
            </>
          )}
          <p className="nota"><Link to="/agenda">Ir para a agenda</Link></p>
        </div>
      </section>
    </main>
  )
}
