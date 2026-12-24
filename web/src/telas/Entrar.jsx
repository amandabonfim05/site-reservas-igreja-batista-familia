import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '../api'
import { useSite } from '../site'
import logo from '../logo.png'
import { Campo, Certo, Erro, useEnvio } from '../partes/basico'

function Folha({ titulo, children }) {
  return (
    <main className="folha">
      <section>
        <header><img src={logo} alt="Igreja Batista da Família" /><h1>{titulo}</h1></header>
        <div>{children}</div>
      </section>
    </main>
  )
}

export function Entrar() {
  const { recarregar } = useSite()
  const ir = useNavigate()
  const [email, setEmail] = useState('')
  const [senha, setSenha] = useState('')
  const { enviando, erro, certo, enviar } = useEnvio()
  return (
    <Folha titulo="Entrar como administrador">
      <form onSubmit={(e) => { e.preventDefault(); enviar(async () => { await api('POST', '/admin/entrar', { email, senha }); await recarregar(); ir('/') }) }}>
        <Campo rotulo="E-mail"><input type="email" required autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} /></Campo>
        <Campo rotulo="Senha"><input type="password" required autoComplete="current-password" value={senha} onChange={(e) => setSenha(e.target.value)} /></Campo>
        <Erro erro={erro} />
        {certo && <Certo>{certo}</Certo>}
        <button className="botao cheio" disabled={enviando}>Entrar</button>
        <button type="button" className="botao claro cheio" disabled={enviando || !email} onClick={() => enviar(async () => (await api('POST', '/admin/acesso', { email })).mensagem)}>Primeiro acesso ou esqueci a senha</button>
        <p className="nota">Para receber o link, preencha o e-mail acima. Para reservar uma sala não é preciso entrar. <Link to="/">Voltar ao site</Link></p>
      </form>
    </Folha>
  )
}

export function CriarSenha() {
  const { recarregar } = useSite()
  const ir = useNavigate()
  const [token] = useState(() => location.hash.slice(1))
  const [senha, setSenha] = useState('')
  const [outra, setOutra] = useState('')
  const { enviando, erro, enviar } = useEnvio()
  return (
    <Folha titulo="Criar senha">
      <form onSubmit={(e) => {
        e.preventDefault()
        enviar(async () => {
          if (senha !== outra) throw new Error('As duas senhas estão diferentes.')
          await api('POST', '/admin/senha', { token, senha })
          await recarregar()
          ir('/', { replace: true })
        })
      }}>
        <Campo rotulo="Nova senha" dica="Pelo menos 10 caracteres."><input type="password" required minLength={10} autoComplete="new-password" value={senha} onChange={(e) => setSenha(e.target.value)} /></Campo>
        <Campo rotulo="Repita a senha"><input type="password" required autoComplete="new-password" value={outra} onChange={(e) => setOutra(e.target.value)} /></Campo>
        <Erro erro={erro} />
        <button className="botao cheio" disabled={enviando}>Salvar e entrar</button>
      </form>
    </Folha>
  )
}
