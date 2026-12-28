import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../estado/providers.dart';
import '../comuns.dart';

class RegistroTela extends ConsumerStatefulWidget {
  const RegistroTela({super.key});

  @override
  ConsumerState<RegistroTela> createState() => _RegistroTelaState();
}

class _RegistroTelaState extends ConsumerState<RegistroTela> {
  final _formKey = GlobalKey<FormState>();
  final _nome = TextEditingController();
  final _email = TextEditingController();
  final _senha = TextEditingController();
  final _confirmacao = TextEditingController();
  bool _enviando = false;
  bool _mostrarSenha = false;
  String? _erro;
  Map<String, String> _errosServidor = const {};

  @override
  void dispose() {
    _nome.dispose();
    _email.dispose();
    _senha.dispose();
    _confirmacao.dispose();
    super.dispose();
  }

  Future<void> _registrar() async {
    if (_enviando) return;
    setState(() => _errosServidor = const {});
    if (!_formKey.currentState!.validate()) return;
    setState(() {
      _enviando = true;
      _erro = null;
    });
    try {
      await ref.read(sessaoProvider.notifier).registrar(_nome.text.trim(), _email.text.trim(), _senha.text);
      if (mounted) context.go('/');
    } on ApiException catch (erro) {
      if (mounted) {
        setState(() {
          _errosServidor = erro.campos;
          _erro = erro.campos.isNotEmpty ? erro.campos.values.join(' ') : erro.mensagemAmigavel;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _erro = 'Algo deu errado. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('Criar conta')),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Form(
                key: _formKey,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      'Comece a treinar seu agente',
                      style: tema.textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      'Depois do cadastro você configura sua empresa e monta o agente em 9 passos.',
                      style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
                    ),
                    const SizedBox(height: 20),
                    if (_erro != null) AvisoErro(mensagem: _erro!),
                    TextFormField(
                      key: const Key('registro-nome'),
                      controller: _nome,
                      textInputAction: TextInputAction.next,
                      decoration: InputDecoration(labelText: 'Seu nome', prefixIcon: const Icon(Icons.person_outline), errorText: _errosServidor['nome']),
                      validator: (valor) => (valor ?? '').trim().isEmpty ? 'Informe seu nome.' : null,
                    ),
                    const SizedBox(height: 12),
                    TextFormField(
                      key: const Key('registro-email'),
                      controller: _email,
                      keyboardType: TextInputType.emailAddress,
                      textInputAction: TextInputAction.next,
                      autocorrect: false,
                      decoration: InputDecoration(labelText: 'E-mail', prefixIcon: const Icon(Icons.mail_outline), errorText: _errosServidor['email']),
                      validator: (valor) {
                        final texto = (valor ?? '').trim();
                        if (texto.isEmpty) return 'Informe seu e-mail.';
                        if (!texto.contains('@') || !texto.contains('.')) return 'Informe um e-mail válido.';
                        return null;
                      },
                    ),
                    const SizedBox(height: 12),
                    TextFormField(
                      key: const Key('registro-senha'),
                      controller: _senha,
                      obscureText: !_mostrarSenha,
                      textInputAction: TextInputAction.next,
                      decoration: InputDecoration(
                        labelText: 'Senha',
                        helperText: 'Mínimo de 8 caracteres.',
                        prefixIcon: const Icon(Icons.lock_outline),
                        errorText: _errosServidor['senha'],
                        suffixIcon: IconButton(
                          tooltip: _mostrarSenha ? 'Ocultar senha' : 'Mostrar senha',
                          icon: Icon(_mostrarSenha ? Icons.visibility_off_outlined : Icons.visibility_outlined),
                          onPressed: () => setState(() => _mostrarSenha = !_mostrarSenha),
                        ),
                      ),
                      validator: (valor) {
                        final texto = valor ?? '';
                        if (texto.isEmpty) return 'Informe uma senha.';
                        if (texto.length < 8) return 'Use pelo menos 8 caracteres.';
                        return null;
                      },
                    ),
                    const SizedBox(height: 12),
                    TextFormField(
                      key: const Key('registro-confirmar'),
                      controller: _confirmacao,
                      obscureText: !_mostrarSenha,
                      textInputAction: TextInputAction.done,
                      onFieldSubmitted: (_) => _registrar(),
                      decoration: const InputDecoration(labelText: 'Confirmar senha', prefixIcon: Icon(Icons.lock_outline)),
                      validator: (valor) {
                        if ((valor ?? '') != _senha.text) return 'As senhas não conferem.';
                        return null;
                      },
                    ),
                    const SizedBox(height: 20),
                    FilledButton(
                      key: const Key('registro-criar'),
                      onPressed: _enviando ? null : _registrar,
                      child: _enviando
                          ? const SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))
                          : const Text('Criar conta'),
                    ),
                    const SizedBox(height: 8),
                    TextButton(
                      key: const Key('registro-ir-login'),
                      onPressed: _enviando ? null : () => context.go('/login'),
                      child: const Text('Já tenho conta — entrar'),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
