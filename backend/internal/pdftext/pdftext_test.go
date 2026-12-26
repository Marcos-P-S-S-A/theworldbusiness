package pdftext

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// gerarPDF monta um PDF 1.4 de uma página com um parágrafo em Helvetica.
func gerarPDF(texto string) []byte {
	stream := "BT /F1 12 Tf 20 100 Td (" + texto + ") Tj ET"
	objetos := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objetos))
	for i, obj := range objetos {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objetos)+1)
	b.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objetos)+1, xref)
	return b.Bytes()
}

func TestExtrairTextoDePDF(t *testing.T) {
	pdf := gerarPDF("Manual da Barbearia: horario de sabado das 8h as 12h.")
	texto, err := Extrair(pdf, 0)
	if err != nil {
		t.Fatalf("Extrair: %v", err)
	}
	if !strings.Contains(texto, "Manual da Barbearia") {
		t.Fatalf("texto extraido inesperado: %q", texto)
	}
}

func TestExtrairRespeitaLimiteDeCaracteres(t *testing.T) {
	pdf := gerarPDF("Manual da Barbearia: horario de sabado das 8h as 12h.")
	texto, err := Extrair(pdf, 20)
	if err != nil {
		t.Fatalf("Extrair: %v", err)
	}
	if runas := []rune(texto); len(runas) != 20 {
		t.Fatalf("tamanho = %d (%q), quer 20", len(runas), texto)
	}
}

func TestExtrairEntradasInvalidas(t *testing.T) {
	if _, err := Extrair(nil, 0); !errors.Is(err, ErrDocumentoVazio) {
		t.Fatalf("vazio: %v", err)
	}
	if _, err := Extrair([]byte("nao sou pdf"), 0); !errors.Is(err, ErrNaoPDF) {
		t.Fatalf("nao-PDF: %v", err)
	}
	// PDF truncado/malformado: não pode entrar em pânico.
	quebrado := append([]byte("%PDF-1.4\n"), []byte("lixo aleatorio sem xref")...)
	_, _ = Extrair(quebrado, 0)
	// PDF válido sem texto: devolve vazio sem erro.
	if texto, err := Extrair(gerarPDF(""), 0); err != nil || texto != "" {
		t.Fatalf("PDF sem texto = %q, %v", texto, err)
	}
}
