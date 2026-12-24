import { useState } from 'react'
import { CalendarDays, Heart, Mail, Pencil, Repeat, Search } from 'lucide-react'
import { api } from '../api'
import { useDados } from '../site'
import { diaDe, formatar, iniciais } from '../tempo'
import { Campo, Erro, Modal, useEnvio } from '../partes/basico'

const simples = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const data = (iso) => (iso ? formatar(diaDe(iso), { day: '2-digit', month: 'short' }) : 'Nenhuma')

export default function Clientes() {
  const { dados, erro, buscar } = useDados('/admin/pessoas', 30_000)
  const [busca, setBusca] = useState('')
  const [editando, setEditando] = useState(null)
  const pessoas = dados ?? []
  const vistas = pessoas.filter((p) => simples(p.nome + ' ' + p.email).includes(simples(busca.trim())))
  return (
    <>
      <header className="topo clientes">
        <h1>Clientes</h1>
        <p>Pessoas que já agendaram uma sala</p>
        <dl>
          <div><dd>{pessoas.length}</dd><dt>Total de pessoas</dt></div>
          <div><dd>{pessoas.filter((p) => p.recorrente).length}</dd><dt>Com reserva semanal</dt></div>
          <div><dd>{pessoas.filter((p) => p.nova).length}</dd><dt>Novas neste mês</dt></div>
        </dl>
      </header>
      <div className="conteudo sobreposto">
        <label className="busca"><Search size={22} aria-hidden="true" /><span className="so-leitor">Buscar</span><input type="search" placeholder="Buscar por nome ou e-mail…" value={busca} onChange={(e) => setBusca(e.target.value)} /></label>
        <Erro erro={erro} />
        {dados && vistas.length === 0 && <p className="vazio">{pessoas.length ? 'Ninguém encontrado com essa busca.' : 'Quem reservar uma sala aparece aqui.'}</p>}
        <div className="pessoas">
          {vistas.map((p) => (
            <article key={p.email} className={p.recorrente ? 'pessoa destaque' : 'pessoa'}>
              <div className="faixa">{p.recorrente && <span><Repeat size={13} aria-hidden="true" />Semanal</span>}</div>
              <span className="foto" aria-hidden="true">{iniciais(p.nome)}</span>
              <h2>{p.nome}</h2>
              <p><Mail size={16} aria-hidden="true" /><a href={'mailto:' + p.email}>{p.email}</a></p>
              <p><CalendarDays size={16} aria-hidden="true" />Próxima reserva: {data(p.proxima)}</p>
              <div className="contas">
                <div><b>{p.reservas}</b><small>{p.reservas === 1 ? 'Reserva' : 'Reservas'}</small></div>
                <div><strong>{data(p.ultima)}</strong><small>Última visita</small></div>
              </div>
              <footer>
                <h3><Heart size={13} aria-hidden="true" />Observações<button className="icone" onClick={() => setEditando(p)} aria-label={'Editar observações de ' + p.nome}><Pencil size={15} /></button></h3>
                <p>{p.observacoes || 'Sem observações'}</p>
              </footer>
            </article>
          ))}
        </div>
      </div>
      {editando && <Observacoes pessoa={editando} aoFechar={() => { setEditando(null); buscar() }} />}
    </>
  )
}

function Observacoes({ pessoa, aoFechar }) {
  const [texto, setTexto] = useState(pessoa.observacoes)
  const { enviando, erro, enviar } = useEnvio()
  return (
    <Modal titulo="Observações" aoFechar={aoFechar}>
      <form onSubmit={(e) => { e.preventDefault(); enviar(async () => { await api('PUT', '/admin/pessoas', { email: pessoa.email, observacoes: texto }); aoFechar() }) }}>
        <Campo rotulo={pessoa.nome} dica="Só os administradores veem este texto."><textarea rows={4} maxLength={500} value={texto} onChange={(e) => setTexto(e.target.value)} /></Campo>
        <Erro erro={erro} />
        <button className="botao cheio" disabled={enviando}>Salvar</button>
      </form>
    </Modal>
  )
}
