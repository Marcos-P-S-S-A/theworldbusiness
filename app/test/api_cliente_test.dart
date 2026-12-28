import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/core/erros.dart';
import 'package:theworldbusiness/core/modelos.dart';
import 'package:theworldbusiness/estado/providers.dart';

import 'apoio/servidor_fake.dart';

void main() {
  ProviderContainer criarContainer(ServidorFake servidor, Armazenamento armazenamento) {
    final container = ProviderContainer(
      overrides: [
        armazenamentoProvider.overrideWithValue(armazenamento),
        httpClientProvider.overrideWithValue(servidor.cliente),
      ],
    );
    addTearDown(container.dispose);
    return container;
  }

  test('renova o access token expirado (refresh) e repete a requisição', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final api = criarContainer(servidor, armazenamento).read(apiProvider);

    await api.registrar('Ana', 'ana@exemplo.com', 'senha-forte-1');
    await api.salvarEmpresa(const EntradaEmpresa(nome: 'Barbearia da Ana', segmentoCnae: '9602-5/01', estado: 'SP', municipios: ['São Paulo']));
    final accessAntigo = servidor.accessToken;
    final refreshAntigo = servidor.refreshToken;

    servidor.expirarAccess = true;
    final empresa = await api.obterEmpresa();

    expect(empresa?.nome, 'Barbearia da Ana');
    expect(servidor.accessToken, isNot(accessAntigo));
    expect(servidor.refreshToken, isNot(refreshAntigo));
    expect(servidor.chamadas.where((c) => c == 'POST /v1/auth/refresh').length, 1);
    expect(await armazenamento.ler('access_token'), servidor.accessToken);
    expect(await armazenamento.ler('refresh_token'), servidor.refreshToken);
  });

  test('sessão expirada sem refresh válido limpa os tokens e devolve 401', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final api = criarContainer(servidor, armazenamento).read(apiProvider);

    await api.registrar('Ana', 'ana@exemplo.com', 'senha-forte-1');
    servidor.expirarAccess = true;
    servidor.refreshToken = 'refresh-de-outra-sessao';

    await expectLater(
      api.obterEmpresa(),
      throwsA(isA<ApiException>().having((e) => e.status, 'status', 401).having((e) => e.codigo, 'codigo', 'token_invalido')),
    );
    expect(await armazenamento.ler('access_token'), isNull);
    expect(await armazenamento.ler('refresh_token'), isNull);
    expect(servidor.chamadas.where((c) => c == 'GET /v1/empresa').length, 1);
  });

  test('erro de validação vira ApiException com campos por campo', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final container = criarContainer(servidor, armazenamento);
    final api = container.read(apiProvider);
    await api.registrar('Ana', 'ana@exemplo.com', 'senha-forte-1');

    try {
      await api.salvarEmpresa(const EntradaEmpresa(nome: '', segmentoCnae: '', estado: ''));
      fail('deveria lançar ApiException');
    } on ApiException catch (erro) {
      expect(erro.status, 422);
      expect(erro.codigo, 'validacao');
      expect(erro.campo('nome'), 'Informe o nome da empresa.');
      expect(erro.campo('segmento_cnae'), isNotNull);
      expect(erro.campo('estado'), isNotNull);
      expect(erro.mensagemAmigavel, isNotEmpty);
    }
  });

  test('restaurarSessao devolve null sem tokens e o usuário com refresh válido', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final api = criarContainer(servidor, armazenamento).read(apiProvider);

    expect(await api.restaurarSessao(), isNull);
    await api.registrar('Ana', 'ana@exemplo.com', 'senha-forte-1');
    servidor.expirarAccess = true;

    final usuario = await api.restaurarSessao();
    expect(usuario?.email, 'ana@exemplo.com');
    expect(servidor.chamadas, contains('POST /v1/auth/refresh'));
  });

  test('fluxo completo de API: empresa, agente, catálogo, teste, assinatura e canais', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final api = criarContainer(servidor, armazenamento).read(apiProvider);

    await api.registrar('Ana Souza', 'ana@exemplo.com', 'senha-forte-1');
    expect(await api.obterEmpresa(), isNull);
    final empresa = await api.salvarEmpresa(const EntradaEmpresa(nome: 'Barbearia da Ana', segmentoCnae: '9602-5/01', estado: 'SP', municipios: ['São Paulo']));
    expect(empresa.nome, 'Barbearia da Ana');

    final agente = await api.criarAgente(EntradaAgente(nome: 'Novo agente', regras: Regras.inicial()));
    expect((await api.listarAgentes()).map((a) => a.id), [agente.id]);
    expect(agente.regras.diasFuncionamento, [0, 1, 2, 3, 4]);
    expect(agente.status, 'rascunho');

    final canais = await api.listarCanais(agente.id);
    expect(canais.single.tipo, 'widget');
    expect(canais.single.identificadorExterno.length, 64);
    expect((await api.iniciarMeta(agente.id)), contains('dialog/oauth'));

    // Catálogo: serviço exige duração; produto exige vender produtos.
    final item = await api.criarItem(agente.id, const EntradaItem(nome: 'Corte', tipo: 'servico', precoCentavos: 4500, duracao: 40, duracaoUnidade: 'minuto'));
    expect((await api.listarCatalogo(agente.id)).single.nome, 'Corte');
    await expectLater(
      api.criarItem(agente.id, const EntradaItem(nome: 'Camiseta', tipo: 'produto_fisico', precoCentavos: 5990)),
      throwsA(isA<ApiException>().having((e) => e.campo('tipo'), 'campo tipo', contains('venda de produtos'))),
    );
    final editado = await api.atualizarItem(item.id, const EntradaItem(nome: 'Corte premium', tipo: 'servico', precoCentavos: 5000, duracao: 45, duracaoUnidade: 'minuto'));
    expect(editado.nome, 'Corte premium');
    await api.excluirItem(item.id);
    expect(await api.listarCatalogo(agente.id), isEmpty);

    // Teste do motor e publicação bloqueada sem assinatura.
    final saudacao = await api.testarAgente(agente.id, '');
    expect(saudacao, contains('Olá! Sou Novo agente'));
    await expectLater(api.publicarAgente(agente.id), throwsA(isA<ApiException>().having((e) => e.status, 'status', 402)));

    // Planos e assinatura PIX.
    final planos = await api.listarPlanos();
    expect(planos.map((p) => p.codigo), ['mensal', 'anual']);
    expect(planos.first.precoCentavos, 19990);
    expect(planos.last.precoCentavos, 179880);
    expect(await api.consultarAssinatura(agente.id), isNull);

    final iniciada = await api.iniciarAssinatura(agente.id, 'mensal');
    expect(iniciada.pix?.copiaECola, startsWith('PIX-COPIA-'));
    expect(iniciada.pagamento.status, 'pendente');
    expect((await api.consultarAssinatura(agente.id))?.pagamentoPendente?.copiaECola, iniciada.pix?.copiaECola);
    // Repetir com a cobrança pendente válida devolve a mesma cobrança (idempotente).
    final repetida = await api.iniciarAssinatura(agente.id, 'mensal');
    expect(repetida.assinatura.id, iniciada.assinatura.id);
    expect(repetida.pix?.copiaECola, iniciada.pix?.copiaECola);
    expect(repetida.pagamento.id, iniciada.pagamento.id);

    servidor.confirmarPagamentoPendente(iniciada.assinatura.id);
    final ativa = await api.consultarAssinatura(agente.id);
    expect(ativa?.ativa, isTrue);
    expect(ativa?.pagamentoPendente, isNull);
    // Com a assinatura ativa, contratar o mesmo plano é conflito.
    await expectLater(api.iniciarAssinatura(agente.id, 'mensal'), throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'assinatura_ja_ativa')));
    expect((await api.publicarAgente(agente.id)).publicado, isTrue);

    // Canais: widget não pode ser excluído.
    await expectLater(api.excluirCanal(canais.single.id), throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'canal_widget_protegido')));

    // Cancelamento suspende o agente e libera nova contratação.
    final cancelada = await api.cancelarAssinatura(ativa!.id);
    expect(cancelada.status, 'cancelada');
    expect((await api.obterAgente(agente.id)).suspenso, isTrue);
    await expectLater(api.cancelarAssinatura(ativa.id), throwsA(isA<ApiException>().having((e) => e.status, 'status', 409)));
  });
}
