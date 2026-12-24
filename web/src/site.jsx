import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { api } from './api'

const Contexto = createContext(null)
export const useSite = () => useContext(Contexto)

export function Site({ children }) {
  const [dados, setDados] = useState(null)
  const [erro, setErro] = useState(null)
  const base = useRef({ servidor: 0, local: 0 })

  const recarregar = useCallback(async () => {
    try {
      const d = await api('GET', '/inicio')
      base.current = { servidor: Date.parse(d.agora + ':00Z'), local: Date.now() }
      setDados(d)
      setErro(null)
    } catch (e) {
      setErro(e)
    }
  }, [])

  useEffect(() => {
    recarregar()
    const t = setInterval(() => !document.hidden && recarregar(), 60_000)
    return () => clearInterval(t)
  }, [recarregar])

  const agora = useCallback(() => new Date(base.current.servidor + Date.now() - base.current.local).toISOString().slice(0, 16), [])

  if (!dados) {
    return (
      <main className="carregando">
        {erro ? (
          <>
            <p>{erro.message}</p>
            <button className="botao" onClick={recarregar}>Tentar de novo</button>
          </>
        ) : (
          <p>Carregando…</p>
        )}
      </main>
    )
  }
  return <Contexto value={{ ...dados, recarregar, agora }}>{children}</Contexto>
}

export function useDados(rota, cada = 0) {
  const [estado, setEstado] = useState({ dados: null, erro: null, rota: null })
  const atual = useRef(rota)
  atual.current = rota
  const buscar = useCallback(async () => {
    try {
      const d = await api('GET', rota)
      if (atual.current === rota) setEstado({ dados: d, erro: null, rota })
    } catch (e) {
      if (atual.current === rota) setEstado((x) => ({ ...x, erro: e }))
    }
  }, [rota])
  useEffect(() => {
    buscar()
    if (!cada) return
    const t = setInterval(() => !document.hidden && buscar(), cada)
    return () => clearInterval(t)
  }, [buscar, cada])
  return { dados: estado.dados, erro: estado.erro, atualizado: estado.rota === rota, buscar }
}
