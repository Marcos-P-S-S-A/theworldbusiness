package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatSucessoEFormatoDaRequisicao(t *testing.T) {
	var recebido requisicaoChat
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Errorf("requisicao inesperada: %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		corpo, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(corpo, &recebido); err != nil {
			t.Errorf("json invalido: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"llama3.1:8b","message":{"role":"assistant","content":"  Olá! Como posso ajudar?  "},"done":true}`))
	}))
	defer servidor.Close()

	cliente := Novo(servidor.URL+"/", "llama3.1:8b")
	resposta, err := cliente.Chat(context.Background(), []Mensagem{
		{Papel: PapelSistema, Conteudo: "Você é a Bia."},
		{Papel: PapelUsuario, Conteudo: "Oi"},
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resposta != "Olá! Como posso ajudar?" {
		t.Fatalf("resposta = %q", resposta)
	}
	if recebido.Modelo != "llama3.1:8b" || recebido.Stream {
		t.Fatalf("modelo/stream inesperados: %+v", recebido)
	}
	if len(recebido.Mensagens) != 2 || recebido.Mensagens[0].Papel != "system" || recebido.Mensagens[1].Conteudo != "Oi" {
		t.Fatalf("mensagens inesperadas: %+v", recebido.Mensagens)
	}
	if recebido.Opcoes["temperature"] != TemperaturaPadrao || recebido.Opcoes["num_predict"] != float64(NumPredictPadrao) || recebido.Opcoes["num_ctx"] != float64(NumCtxPadrao) {
		t.Fatalf("opcoes inesperadas: %+v", recebido.Opcoes)
	}
	if cliente.URL() != servidor.URL || cliente.Modelo() != "llama3.1:8b" {
		t.Fatalf("getters = %q, %q", cliente.URL(), cliente.Modelo())
	}
}

func TestChatRepeteEmFalhaTransitoria(t *testing.T) {
	var chamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if chamadas.Add(1) == 1 {
			http.Error(w, "sobrecarga", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"},"done":true}`))
	}))
	defer servidor.Close()

	cliente := Novo(servidor.URL, "m", ComTentativas(2, time.Millisecond))
	resposta, err := cliente.Chat(context.Background(), []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}})
	if err != nil || resposta != "ok" {
		t.Fatalf("Chat = %q, %v", resposta, err)
	}
	if chamadas.Load() != 2 {
		t.Fatalf("chamadas = %d, quer 2", chamadas.Load())
	}
}

func TestChatErro4xxNaoRepete(t *testing.T) {
	var chamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chamadas.Add(1)
		http.Error(w, `{"error":"model 'm' not found"}`, http.StatusNotFound)
	}))
	defer servidor.Close()

	cliente := Novo(servidor.URL, "m", ComTentativas(3, time.Millisecond))
	_, err := cliente.Chat(context.Background(), []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("erro = %v, querer mencionar 404", err)
	}
	if chamadas.Load() != 1 {
		t.Fatalf("4xx nao deveria repetir: chamadas = %d", chamadas.Load())
	}
}

func TestChatErroAposTodasAsTentativas(t *testing.T) {
	var chamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chamadas.Add(1)
		http.Error(w, "indisponivel", http.StatusInternalServerError)
	}))
	defer servidor.Close()

	cliente := Novo(servidor.URL, "m", ComTentativas(2, time.Millisecond))
	if _, err := cliente.Chat(context.Background(), []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}}); err == nil {
		t.Fatal("deveria falhar apos as tentativas")
	}
	if chamadas.Load() != 2 {
		t.Fatalf("chamadas = %d, quer 2", chamadas.Load())
	}
}

func TestChatRespostaVaziaEErroDoOllama(t *testing.T) {
	casos := map[string]struct {
		corpo  string
		quer   error
		trecho string
	}{
		"vazia":         {`{"message":{"role":"assistant","content":"   "},"done":true}`, ErrRespostaVazia, ""},
		"erro no corpo": {`{"error":"modelo nao carregado"}`, nil, "modelo nao carregado"},
		"json invalido": {`nao e json`, nil, "invalida"},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(caso.corpo))
			}))
			defer servidor.Close()

			cliente := Novo(servidor.URL, "m", ComTentativas(1, 0))
			_, err := cliente.Chat(context.Background(), []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}})
			if err == nil {
				t.Fatal("deveria retornar erro")
			}
			if caso.quer != nil && !errors.Is(err, caso.quer) {
				t.Fatalf("erro = %v, quer %v", err, caso.quer)
			}
			if caso.trecho != "" && !strings.Contains(err.Error(), caso.trecho) {
				t.Fatalf("erro = %v, querer conter %q", err, caso.trecho)
			}
		})
	}
}

func TestChatSemModeloOuSemMensagens(t *testing.T) {
	if _, err := Novo("", "").Chat(context.Background(), []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}}); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("erro = %v, quer ErrNaoConfigurado", err)
	}
	if _, err := Novo("http://localhost:1", "m").Chat(context.Background(), nil); err == nil {
		t.Fatal("sem mensagens deveria falhar")
	}
}

func TestChatContextoCancelado(t *testing.T) {
	var chamadas atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chamadas.Add(1)
		_, _ = w.Write([]byte(`{"message":{"content":"ok"}}`))
	}))
	defer servidor.Close()

	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	cliente := Novo(servidor.URL, "m", ComTentativas(2, time.Millisecond))
	if _, err := cliente.Chat(ctx, []Mensagem{{Papel: PapelUsuario, Conteudo: "Oi"}}); err == nil {
		t.Fatal("contexto cancelado deveria falhar")
	}
	if chamadas.Load() != 0 {
		t.Fatalf("nao deveria chamar o servidor com contexto cancelado: %d", chamadas.Load())
	}
}

func TestModelosEPossuiModelo(t *testing.T) {
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3.1:8b"},{"name":"qwen2.5:7b-instruct"},{"name":"phi3:latest"}]}`))
	}))
	defer servidor.Close()

	cliente := Novo(servidor.URL, "llama3.1:8b")
	modelos, err := cliente.Modelos(context.Background())
	if err != nil || len(modelos) != 3 {
		t.Fatalf("Modelos = %v, %v", modelos, err)
	}
	casos := map[string]bool{"llama3.1:8b": true, "llama3.1": false, "phi3": true, "inexistente": false}
	for modelo, esperado := range casos {
		ok, err := Novo(servidor.URL, modelo).PossuiModelo(context.Background())
		if err != nil || ok != esperado {
			t.Errorf("PossuiModelo(%q) = %v, %v; quer %v", modelo, ok, err, esperado)
		}
	}
}

func TestURLPadrao(t *testing.T) {
	if u := Novo("  ", "m").URL(); u != URLPadrao {
		t.Fatalf("URL padrao = %q, quer %q", u, URLPadrao)
	}
}
