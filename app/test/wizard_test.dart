import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';

import 'apoio/app_teste.dart';
import 'apoio/servidor_fake.dart';

void main() {
  testWidgets('wizard completo: negócio, agente, regras, catálogo, teste, PIX e publicação', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final agenteId = servidor.agentes.values.single['id'] as String;
    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(find.text('Bia'), findsOneWidget);

    // Abre o wizard pelo cartão do agente no painel.
    await tocar(tester, find.byKey(Key('agente-$agenteId')));
    expect(find.text('Passo 1 de 9 · Negócio'), findsOneWidget);
    expect(find.text('Seu negócio'), findsOneWidget);

    // Passo 1 (Negócio): salva a empresa.
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 2 de 9 · Agente'), findsOneWidget);

    // Passo 2 (Agente): nome e apresentação.
    await digitar(tester, find.byKey(const Key('wizard-nome')), 'Bia da Barbearia');
    await digitar(tester, find.byKey(const Key('wizard-apresentacao')), 'Atendimento da Barbearia da Ana');
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 3 de 9 · Atendimento'), findsOneWidget);
    expect(servidor.agentes[agenteId]!['nome'], 'Bia da Barbearia');

    // Passo 3 (Atendimento): mantém o padrão (segunda a sexta, 09:00-18:00).
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 4 de 9 · Vendas'), findsOneWidget);
    var regras = (servidor.agentes[agenteId]!['regras'] as Map).cast<String, dynamic>();
    expect(regras['realiza_agendamentos'], true);
    expect(regras['dias_funcionamento'], [0, 1, 2, 3, 4]);

    // Passo 4 (Vendas): liga vendas e marca produto físico.
    await tocar(tester, find.widgetWithText(SwitchListTile, 'Vende produtos'));
    await tocar(tester, find.widgetWithText(FilterChip, 'Produto físico'));
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 5 de 9 · Catálogo'), findsOneWidget);
    regras = (servidor.agentes[agenteId]!['regras'] as Map).cast<String, dynamic>();
    expect(regras['vende_produtos'], true);
    expect(regras['tipos_produto'], ['produto_fisico']);

    // Passo 5 (Catálogo): adiciona um serviço pelo diálogo.
    await tocar(tester, find.byKey(const Key('catalogo-adicionar')));
    expect(find.text('Novo item do catálogo'), findsOneWidget);
    await digitar(tester, find.byKey(const Key('item-preco')), 'abc');
    await tocar(tester, find.byKey(const Key('item-salvar')));
    expect(find.text('Informe o nome do item.'), findsOneWidget);
    expect(find.text('Informe um preço válido (ex.: 199,90).'), findsOneWidget);
    await digitar(tester, find.byKey(const Key('item-nome')), 'Corte masculino');
    await digitar(tester, find.byKey(const Key('item-preco')), '45,00');
    await digitar(tester, find.byKey(const Key('item-duracao')), '40');
    await tocar(tester, find.byKey(const Key('item-salvar')));
    expect(find.text('Novo item do catálogo'), findsNothing);
    expect(find.text('Corte masculino'), findsOneWidget);
    expect(find.textContaining('R\$ 45,00'), findsOneWidget);
    expect(find.text('1 de 10 itens'), findsOneWidget);
    final item = servidor.itens.values.single;
    expect(item['nome'], 'Corte masculino');
    expect(item['preco_centavos'], 4500);
    expect(item['duracao'], 40);
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 6 de 9 · Instruções'), findsOneWidget);

    // Passo 6 (Instruções): regras-limite.
    await digitar(tester, find.byKey(const Key('wizard-regras-limite')), 'Nunca prometa descontos.');
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 7 de 9 · Contato'), findsOneWidget);
    regras = (servidor.agentes[agenteId]!['regras'] as Map).cast<String, dynamic>();
    expect(regras['regras_limite'], 'Nunca prometa descontos.');

    // Passo 7 (Contato): altera o WhatsApp de transferência.
    await digitar(tester, find.byKey(const Key('wizard-whatsapp-transferencia')), '+55 (11) 97777-6666');
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 8 de 9 · Teste'), findsOneWidget);
    expect(servidor.agentes[agenteId]!['whatsapp_transferencia'], '+55 (11) 97777-6666');

    // Passo 8 (Teste): saudação inicial e pergunta ao agente.
    expect(find.textContaining('Olá! Sou Bia da Barbearia'), findsOneWidget);
    expect(find.textContaining('Corte masculino por R\$ 45,00'), findsOneWidget);
    await digitar(tester, find.byKey(const Key('teste-mensagem')), 'Quanto custa o corte?');
    await tocar(tester, find.byKey(const Key('teste-enviar')));
    expect(find.text('Quanto custa o corte?'), findsWidgets);
    expect(find.textContaining('Resposta de Bia da Barbearia para: Quanto custa o corte?'), findsOneWidget);
    final chamadasTeste = servidor.chamadas.where((c) => c == 'POST /v1/agentes/$agenteId/teste').length;
    expect(chamadasTeste, 2); // saudação inicial + pergunta
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 9 de 9 · Ativar'), findsOneWidget);

    // Passo 9 (Ativar): contrata o PIX mensal, confirma o pagamento e publica.
    expect(find.text('Rascunho'), findsOneWidget);
    expect(find.byKey(const Key('ativar-publicar')), findsOneWidget);
    await tocar(tester, find.byKey(const Key('ativar-plano-mensal')));
    expect(contemSelecionavel(tester, 'PIX-COPIA-'), isTrue);
    expect(find.text('PIX-COPIA-tx-'), findsNothing);
    final assinatura = servidor.assinaturas.values.single;
    expect(assinatura['status'], 'pendente');
    expect(assinatura['plano'], 'mensal');
    final pagamento = servidor.pagamentos[assinatura['id']]!.single;
    expect(pagamento['valor_centavos'], 19990);
    expect(pagamento['tipo'], 'assinatura');

    // Publicar antes de pagar é recusado pela API (402 assinatura_inativa).
    await tocar(tester, find.byKey(const Key('ativar-publicar')));
    expect(servidor.agentes[agenteId]!['status'], 'rascunho');
    expect(find.textContaining('assinatura ativa'), findsWidgets);

    // Confirma o pagamento (webhook) e atualiza o status na tela.
    servidor.confirmarPagamentoPendente(assinatura['id'] as String);
    await tocar(tester, find.byKey(const Key('ativar-atualizar-status')));
    expect(find.text('Ativa'), findsOneWidget);
    expect(contemSelecionavel(tester, 'PIX-COPIA-'), isFalse);
    expect(servidor.assinaturas[assinatura['id']]!['status'], 'ativa');

    // Publica o agente.
    await tocar(tester, find.byKey(const Key('ativar-publicar')));
    expect(servidor.agentes[agenteId]!['status'], 'publicado');
    expect(find.text('Publicado'), findsWidgets);
    // Espera o SnackBar de confirmação sumir para não cobrir o botão do rodapé.
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();

    // Canais: widget conectado com chave e snippet; conectar Meta mostra o link.
    expect(find.text('Widget do site'), findsOneWidget);
    expect(find.text('Conectado'), findsWidgets);
    expect(contemSelecionavel(tester, 'widget.js'), isTrue);
    await tocar(tester, find.byKey(const Key('ativar-conectar-meta')));
    expect(contemSelecionavel(tester, 'dialog/oauth'), isTrue);
    expect(find.text('Copiar link de autorização'), findsOneWidget);

    // Concluir volta ao painel com o agente publicado.
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(find.text('Bia da Barbearia'), findsOneWidget);
    expect(find.text('Publicado'), findsWidgets);
    await encerrar(tester);
  });

  testWidgets('wizard valida modalidade obrigatória no passo Atendimento', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final agenteId = servidor.agentes.values.single['id'] as String;
    await abrirApp(tester, servidor, armazenamento);

    await tocar(tester, find.byKey(Key('agente-$agenteId')));
    await tocar(tester, find.byKey(const Key('wizard-continuar'))); // passo 1
    await tocar(tester, find.byKey(const Key('wizard-continuar'))); // passo 2
    expect(find.text('Passo 3 de 9 · Atendimento'), findsOneWidget);

    // Desmarca a única modalidade e tenta avançar: a API devolve o erro do campo.
    await tocar(tester, find.widgetWithText(FilterChip, 'No meu local'));
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 3 de 9 · Atendimento'), findsOneWidget);
    expect(find.textContaining('Selecione ao menos uma modalidade'), findsOneWidget);
    expect((servidor.agentes[agenteId]!['regras'] as Map)['modalidades'], ['local_atendimento']);

    // Marca online e avança.
    await tocar(tester, find.widgetWithText(FilterChip, 'Online'));
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 4 de 9 · Vendas'), findsOneWidget);
    expect((servidor.agentes[agenteId]!['regras'] as Map)['modalidades'], ['atendimentos_online']);
    await encerrar(tester);
  });

  testWidgets('painel cria um novo agente e o exclui com confirmação', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento);
    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('Você ainda não tem agentes.'), findsOneWidget);
    await tocar(tester, find.byKey(const Key('painel-criar-primeiro-agente')));
    expect(find.text('Passo 1 de 9 · Negócio'), findsOneWidget);
    expect(servidor.agentes.values.single['nome'], 'Novo agente');

    // Volta ao painel e exclui o agente criado.
    await tocar(tester, find.byType(BackButton));
    expect(find.text('Painel do empresário'), findsOneWidget);
    final agenteId = servidor.agentes.values.single['id'] as String;
    expect(find.byKey(Key('agente-$agenteId')), findsOneWidget);
    await tocar(tester, find.byTooltip('Ações do agente'));
    await tester.tap(find.text('Excluir').last);
    await tester.pumpAndSettle();
    expect(find.text('Excluir agente'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Excluir'));
    await tester.pumpAndSettle();
    expect(servidor.agentes, isEmpty);
    expect(find.text('Você ainda não tem agentes.'), findsOneWidget);
    await encerrar(tester);
  });

  testWidgets('passo Ativar faz upgrade mensal para anual com PIX', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final usuario = await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final agenteId = servidor.agentes.values.single['id'] as String;
    await abrirApp(tester, servidor, armazenamento);

    await tocar(tester, find.byKey(Key('agente-$agenteId')));
    // Percorre os passos salvando os dados padrão até o passo 9 (Ativar).
    for (var passo = 1; passo <= 8; passo++) {
      await tocar(tester, find.byKey(const Key('wizard-continuar')));
    }
    expect(find.text('Passo 9 de 9 · Ativar'), findsOneWidget);

    // Contrata o mensal e confirma o pagamento.
    await tocar(tester, find.byKey(const Key('ativar-plano-mensal')));
    final assinatura = servidor.assinaturas.values.single;
    servidor.confirmarPagamentoPendente(assinatura['id'] as String);
    await tocar(tester, find.byKey(const Key('ativar-atualizar-status')));
    expect(find.text('Ativa'), findsOneWidget);

    // Com o mensal ativo, aparece o upgrade para o anual com crédito de R$ 90,00.
    expect(find.text('Upgrade para o plano anual'), findsOneWidget);
    await tocar(tester, find.widgetWithText(OutlinedButton, 'Fazer upgrade para o anual'));
    expect(contemSelecionavel(tester, 'PIX-COPIA-'), isTrue);
    final pagamentos = servidor.pagamentos[assinatura['id']]!;
    final upgrade = pagamentos.last;
    expect(upgrade['tipo'], 'upgrade');
    expect(upgrade['valor_centavos'], 179880 - 9000);
    expect(servidor.assinaturas[assinatura['id']]!['plano'], 'mensal');

    servidor.confirmarPagamentoPendente(assinatura['id'] as String);
    await tocar(tester, find.byKey(const Key('ativar-atualizar-status')));
    expect(servidor.assinaturas[assinatura['id']]!['plano'], 'anual');
    expect(find.textContaining('Plano Anual'), findsOneWidget);
    expect(find.text('Plano anual ativo.'), findsOneWidget);

    // Cancelar a assinatura suspende o agente publicado e libera nova contratação.
    await tocar(tester, find.byKey(const Key('ativar-publicar')));
    expect(servidor.agentes[agenteId]!['status'], 'publicado');
    await tocar(tester, find.widgetWithText(TextButton, 'Cancelar assinatura'));
    await tester.tap(find.widgetWithText(FilledButton, 'Cancelar assinatura'));
    await tester.pumpAndSettle();
    expect(servidor.assinaturas[assinatura['id']]!['status'], 'cancelada');
    expect(servidor.agentes[agenteId]!['status'], 'suspenso');
    expect(find.text('Suspenso'), findsOneWidget);
    expect(find.byKey(const Key('ativar-plano-mensal')), findsOneWidget);
    expect(usuario['nome'], 'Ana');
    await encerrar(tester);
  });
}
