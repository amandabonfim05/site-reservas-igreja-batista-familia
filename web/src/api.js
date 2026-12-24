export class ErroApi extends Error {
  constructor({ tipo, mensagem, dados }, codigo) {
    super(mensagem)
    this.tipo = tipo
    this.dados = dados
    this.codigo = codigo
  }
}

let guardados = []

export async function api(metodo, rota, corpo) {
  let r
  try {
    r = await fetch('/api' + rota, {
      method: metodo,
      headers: { 'Content-Type': 'application/json' },
      body: metodo === 'GET' ? undefined : JSON.stringify(corpo ?? {}),
    })
  } catch {
    if (guardados.length < 5) guardados.push(`sem conexão em ${metodo} ${rota.split(/[/?]/)[1]} às ${new Date().toLocaleString('pt-BR')}`)
    throw new ErroApi({ tipo: 'conexao', mensagem: 'Não conseguimos falar com o site. Confira sua internet e tente de novo.' })
  }
  if (guardados.length) {
    const lista = guardados
    guardados = []
    lista.forEach((d) => registrarErro(d))
  }
  let dados = null
  try {
    dados = await r.json()
  } catch {
  }
  if (!r.ok || dados === null) {
    throw new ErroApi(dados?.erro ?? { tipo: 'interno', mensagem: 'O site não respondeu como esperado. Tente de novo em instantes.' }, dados?.codigo)
  }
  return dados
}

export function registrarErro(detalhe) {
  fetch('/api/erros', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ tela: location.pathname.split('/')[1] || 'dashboard', detalhe: String(detalhe).slice(0, 1500) }),
  }).catch(() => {})
}
