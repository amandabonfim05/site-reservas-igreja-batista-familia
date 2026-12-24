const utc = (dia) => new Date(dia + 'T00:00:00Z')
const texto = (d) => d.toISOString().slice(0, 10)

export const diaDe = (iso) => iso.slice(0, 10)
export const horaDe = (iso) => iso.slice(11, 16)
export const semana = (dia) => utc(dia).getUTCDay()

export function somarDias(dia, n) {
  const d = utc(dia)
  d.setUTCDate(d.getUTCDate() + n)
  return texto(d)
}

export function somarMeses(dia, n) {
  const d = utc(dia)
  d.setUTCMonth(d.getUTCMonth() + n)
  return texto(d)
}

export const minutos = (hhmm) => Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5))
export const hhmm = (m) => String(Math.floor(m / 60) % 24).padStart(2, '0') + ':' + String(m % 60).padStart(2, '0')
export const fimEmMinutos = (iso) => minutos(horaDe(iso)) || 1440

export const formatar = (dia, opcoes) => new Intl.DateTimeFormat('pt-BR', { timeZone: 'UTC', ...opcoes }).format(utc(dia))
export const curta = (dia) => formatar(dia, { day: '2-digit', month: '2-digit', year: 'numeric' })
export const longa = (dia) => formatar(dia, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
export const periodo = (o) => `${horaDe(o.inicio)} às ${horaDe(o.fim)}`

export const DIAS = ['Domingo', 'Segunda', 'Terça', 'Quarta', 'Quinta', 'Sexta', 'Sábado']

export function nomeSala(s) {
  if (s.predio === 'antigo') return 'Templo Antigo – ' + s.nome
  if (s.predio === 'novo') return 'Templo Novo – ' + s.nome
  return 'Templo – ' + s.nome
}

export const GRUPOS = [
  ['salao', 'Templo'],
  ['antigo', 'Templo Antigo'],
  ['novo', 'Templo Novo'],
]

export function iniciais(nome) {
  const p = nome.trim().split(/\s+/)
  return ((p[0]?.[0] ?? '') + (p.length > 1 ? p.at(-1)[0] : '')).toUpperCase()
}
