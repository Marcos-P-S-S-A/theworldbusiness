// Package pdftext extrai o texto de PDFs (manual de instruções do agente)
// para alimentar o contexto do motor de conversa.
package pdftext

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// MaxCaracteresPadrao é o trecho máximo aproveitado do manual no prompt.
const MaxCaracteresPadrao = 8000

// Erros do pacote pdftext.
var (
	ErrDocumentoVazio = errors.New("pdftext: documento vazio")
	ErrNaoPDF         = errors.New("pdftext: arquivo nao e um PDF")
)

// Extrair devolve o texto do PDF em ordem de páginas, normalizado e limitado a max caracteres.
// Páginas sem texto (imagens) ou com falha de leitura são ignoradas; só retorna erro se o PDF
// não puder ser aberto.
func Extrair(conteudo []byte, max int) (texto string, err error) {
	if len(conteudo) == 0 {
		return "", ErrDocumentoVazio
	}
	if !bytes.HasPrefix(conteudo, []byte("%PDF-")) {
		return "", ErrNaoPDF
	}
	if max <= 0 {
		max = MaxCaracteresPadrao
	}

	// A biblioteca de PDFs pode entrar em pânico com arquivos malformados.
	defer func() {
		if r := recover(); r != nil {
			texto = ""
			err = fmt.Errorf("pdftext: falha ao ler o PDF: %v", r)
		}
	}()

	leitor, err := pdf.NewReader(bytes.NewReader(conteudo), int64(len(conteudo)))
	if err != nil {
		return "", fmt.Errorf("pdftext: %w", err)
	}

	total := leitor.NumPage()
	if total <= 0 {
		return "", nil
	}

	var partes []string
	usados := 0
	for pagina := 1; pagina <= total && usados < max; pagina++ {
		p := leitor.Page(pagina)
		bruto, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		limpo := normalizar(bruto)
		if limpo == "" {
			continue
		}
		restante := max - usados
		trecho := limitar(limpo, restante)
		partes = append(partes, trecho)
		usados += utf8.RuneCountInString(trecho) + 1
	}
	return strings.Join(partes, "\n"), nil
}

// normalizar troca quebras de linha e espaços repetidos por espaços simples.
func normalizar(texto string) string {
	return strings.Join(strings.Fields(texto), " ")
}

func limitar(texto string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(texto) <= max {
		return texto
	}
	runas := []rune(texto)
	return string(runas[:max])
}
