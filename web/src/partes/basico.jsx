import { useEffect, useId, useRef, useState } from 'react'
import { CircleAlert, CircleCheck, X } from 'lucide-react'

export function Erro({ erro }) {
  if (!erro) return null
  return (
    <div className="mensagem erro" role="alert">
      <CircleAlert size={20} aria-hidden="true" />
      <div>
        {erro.message}
        {erro.codigo && <small>Código do erro: {erro.codigo}</small>}
      </div>
    </div>
  )
}

export function Certo({ children }) {
  return (
    <div className="mensagem certo" role="status">
      <CircleCheck size={20} aria-hidden="true" />
      <div>{children}</div>
    </div>
  )
}

export function Modal({ titulo, aoFechar, largo, children }) {
  const ref = useRef(null)
  const id = useId()
  useEffect(() => {
    const d = ref.current
    if (!d.open) d.showModal()
  }, [])
  return (
    <dialog ref={ref} className={largo ? 'modal largo' : 'modal'} aria-labelledby={id} onCancel={(e) => { e.preventDefault(); aoFechar() }}>
      <header>
        <h2 id={id}>{titulo}</h2>
        <button type="button" className="icone" onClick={aoFechar} aria-label="Fechar"><X size={20} /></button>
      </header>
      <div className="modal-corpo">{children}</div>
    </dialog>
  )
}

export function Campo({ rotulo, dica, children }) {
  return (
    <label className="campo">
      <span>{rotulo}</span>
      {children}
      {dica && <small>{dica}</small>}
    </label>
  )
}

export function useEnvio() {
  const [enviando, setEnviando] = useState(false)
  const [erro, setErro] = useState(null)
  const [certo, setCerto] = useState('')
  async function enviar(f) {
    if (enviando) return
    setEnviando(true)
    setErro(null)
    setCerto('')
    try {
      const msg = await f()
      if (typeof msg === 'string') setCerto(msg)
    } catch (e) {
      setErro(e)
    } finally {
      setEnviando(false)
    }
  }
  return { enviando, erro, certo, enviar, setErro, setCerto }
}
