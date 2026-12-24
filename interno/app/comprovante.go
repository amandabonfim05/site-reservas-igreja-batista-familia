package app

import (
	"bytes"
	_ "embed"
	"fmt"
	"net/http"
	"strings"
)

//go:embed logo.jpg
var logo []byte

const logoLargura, logoAltura = 378, 264

type pdf struct {
	paginas []*bytes.Buffer
}

func (p *pdf) nova() *bytes.Buffer {
	b := &bytes.Buffer{}
	p.paginas = append(p.paginas, b)
	return b
}

func winAnsi(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '–':
			r = 0x96
		case r == '—':
			r = 0x97
		case r == '’':
			r = 0x92
		case r > 0xFF || r < 0x20 || (r >= 0x7F && r < 0xA0):
			r = '?'
		}
		if r == '(' || r == ')' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(byte(r))
	}
	return b.String()
}

func texto(b *bytes.Buffer, fonte string, tam, x, y float64, cor, s string) {
	fmt.Fprintf(b, "BT %s rg /%s %.1f Tf %.1f %.1f Td (%s) Tj ET\n", cor, fonte, tam, x, y, winAnsi(s))
}

func (p *pdf) bytes() []byte {
	var out bytes.Buffer
	var pos []int
	obj := func(s string) {
		pos = append(pos, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(pos), s)
	}
	out.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R /Lang (pt-BR) >>")
	var filhos strings.Builder
	for i := range p.paginas {
		fmt.Fprintf(&filhos, "%d 0 R ", 6+i*2)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", filhos.String(), len(p.paginas)))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", logoLargura, logoAltura, len(logo), logo))
	for i, c := range p.paginas {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> /XObject << /Logo 5 0 R >> >> /Contents %d 0 R >>", 7+i*2))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), c.String()))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(pos)+1)
	for _, n := range pos {
		fmt.Fprintf(&out, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(pos)+1, xref)
	return out.Bytes()
}

const (
	corGrafite = "0.176 0.176 0.176"
	corCinza   = "0.373 0.373 0.373"
	corAzul    = "0 0.451 0.553"
	corDourado = "0.773 0.647 0.431"
)

func (a *App) comprovantePDF(w http.ResponseWriter, r *http.Request) (any, error) {
	p, err := a.pedido(r.Context(), a.DB, "codigo", strings.ToUpper(r.PathValue("codigo")))
	if err != nil {
		return nil, err
	}
	if p.Status != "confirmado" {
		return nil, falha(409, "comprovante", "O comprovante só fica disponível para reservas confirmadas.")
	}
	return arquivoPDF{"comprovante-" + p.Codigo + ".pdf", a.montarPDF(p)}, nil
}

type arquivoPDF struct {
	nome     string
	conteudo []byte
}

func (a *App) montarPDF(p Pedido) []byte {
	doc := &pdf{}
	b := doc.nova()
	altura := 80.0
	largura := altura * logoLargura / logoAltura
	fmt.Fprintf(b, "q %.1f 0 0 %.1f 48 742 cm /Logo Do Q\n", largura, altura)
	texto(b, "F2", 22, 48+largura+28, 784, corGrafite, "Comprovante de reserva")
	texto(b, "F1", 12, 48+largura+28, 764, corCinza, "Apresente este documento se for solicitado")
	fmt.Fprintf(b, "%s rg 0 718 595 4 re f\n", corDourado)
	texto(b, "F1", 11, 48, 684, corCinza, "Reservado por")
	nome := []rune(p.Nome)
	if len(nome) > 46 {
		texto(b, "F2", 16, 48, 662, corGrafite, string(nome[:46]))
		texto(b, "F2", 16, 48, 642, corGrafite, string(nome[46:]))
	} else {
		texto(b, "F2", 16, 48, 662, corGrafite, p.Nome)
	}
	texto(b, "F1", 11, 400, 684, corCinza, "Código")
	texto(b, "F2", 16, 400, 662, corAzul, p.Codigo)
	ativas := p.ativas()
	titulo := "Sala e horário"
	if len(ativas) > 1 {
		titulo = fmt.Sprintf("Salas e horários (%d datas)", len(ativas))
	}
	texto(b, "F1", 11, 48, 606, corCinza, titulo)
	y := 584.0
	for _, o := range ativas {
		if y < 80 {
			b = doc.nova()
			y = 780
		}
		sala := []rune(o.Sala)
		if len(sala) > 70 {
			sala = append(sala[:69], '.')
		}
		texto(b, "F2", 12, 48, y, corGrafite, string(sala))
		texto(b, "F1", 12, 48, y-16, corGrafite, a.extenso(o.Inicio, o.Fim))
		fmt.Fprintf(b, "0.894 0.894 0.894 rg 48 %.1f 499 0.8 re f\n", y-26)
		y -= 44
	}
	texto(b, "F1", 9, 48, 44, corCinza, "Reserva feita em "+p.CriadoEm.In(a.fuso).Format("02/01/2006 às 15:04")+". Confira a situação atual em "+a.URL+"/comprovante/"+p.Codigo)
	return doc.bytes()
}
