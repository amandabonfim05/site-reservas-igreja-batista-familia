import { Download, Mail, MessageCircle } from 'lucide-react'
import { diaDe, longa, periodo } from '../tempo'

export function textoReserva(p) {
  const datas = p.ocorrencias.filter((o) => o.ativa)
  const linhas = datas.slice(0, 8).map((o) => `${o.sala}: ${longa(diaDe(o.inicio))}, das ${periodo(o)}`)
  if (datas.length > 8) linhas.push(`e mais ${datas.length - 8} datas`)
  return `Olá! Sala reservada na Igreja Batista da Família.\n\nReservado por: ${p.nome}\n${linhas.join('\n')}\n\nComprovante: ${location.origin}/comprovante/${p.codigo}`
}

export function Compartilhar({ reserva }) {
  if (reserva.status !== 'confirmado') return null
  const t = encodeURIComponent(textoReserva(reserva))
  return (
    <div className="acoes">
      <a className="botao" href={`/api/comprovante/${reserva.codigo}/pdf`} download><Download size={18} aria-hidden="true" />Baixar comprovante</a>
      <a className="botao claro" href={`https://wa.me/?text=${t}`} target="_blank" rel="noreferrer"><MessageCircle size={18} aria-hidden="true" />Enviar por WhatsApp</a>
      <a className="botao claro" href={`mailto:?subject=${encodeURIComponent('Sala reservada')}&body=${t}`}><Mail size={18} aria-hidden="true" />Enviar por e-mail</a>
    </div>
  )
}
