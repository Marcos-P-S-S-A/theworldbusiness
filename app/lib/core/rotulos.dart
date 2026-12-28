/// Rótulos em português para os códigos usados pela API.
library;

const Map<String, String> rotulosModalidades = {
  'local_atendimento': 'No meu local',
  'atendimentos_online': 'Online',
  'vai_ate_cliente': 'Vou até o cliente',
};

const Map<String, String> rotulosTiposProduto = {
  'produto_fisico': 'Produto físico',
  'produto_virtual': 'Produto virtual',
  'imovel': 'Imóvel',
};

const Map<String, String> rotulosTiposItem = {
  'servico': 'Serviço',
  'produto_fisico': 'Produto físico',
  'produto_virtual': 'Produto virtual',
  'imovel': 'Imóvel',
};

const Map<String, String> rotulosUnidades = {
  'minuto': 'minuto(s)',
  'hora': 'hora(s)',
  'dia': 'dia(s)',
};

const Map<int, String> rotulosDias = {
  0: 'Segunda-feira',
  1: 'Terça-feira',
  2: 'Quarta-feira',
  3: 'Quinta-feira',
  4: 'Sexta-feira',
  5: 'Sábado',
  6: 'Domingo',
};

const Map<int, String> rotulosDiasCurtos = {
  0: 'Seg',
  1: 'Ter',
  2: 'Qua',
  3: 'Qui',
  4: 'Sex',
  5: 'Sáb',
  6: 'Dom',
};

const Map<String, String> rotulosStatusAgente = {
  'rascunho': 'Rascunho',
  'publicado': 'Publicado',
  'suspenso': 'Suspenso',
};

const Map<String, String> rotulosStatusAssinatura = {
  'pendente': 'Aguardando pagamento',
  'ativa': 'Ativa',
  'expirada': 'Expirada',
  'cancelada': 'Cancelada',
};

const Map<String, String> rotulosPlanos = {
  'mensal': 'Mensal',
  'anual': 'Anual',
};

const Map<String, String> rotulosCanais = {
  'widget': 'Widget do site',
  'whatsapp': 'WhatsApp',
  'messenger': 'Messenger',
  'instagram': 'Instagram',
};

const Map<String, String> rotulosStatusCanal = {
  'conectado': 'Conectado',
  'desconectado': 'Desconectado',
  'erro': 'Erro',
};

const List<String> ufs = [
  'AC', 'AL', 'AP', 'AM', 'BA', 'CE', 'DF', 'ES', 'GO', 'MA', 'MT', 'MS', 'MG',
  'PA', 'PB', 'PR', 'PE', 'PI', 'RJ', 'RN', 'RS', 'RO', 'RR', 'SC', 'SP', 'SE', 'TO',
];

/// Nome do arquivo/página de cada etapa do wizard de treinamento (9 passos).
const List<String> etapasWizard = [
  'Negócio',
  'Agente',
  'Atendimento',
  'Vendas',
  'Catálogo',
  'Instruções',
  'Contato',
  'Teste',
  'Ativar',
];
