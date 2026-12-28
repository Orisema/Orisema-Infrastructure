# Roadmap

Etapas propostas, sem datas prometidas.

O plano verificável para as versões experimentais está em
[docs/ALPHA_ROADMAP.md](docs/ALPHA_ROADMAP.md). As Alphas 1–10 foram publicadas.
A Alpha 10 concluiu os gates de prontidão operacional e foi publicada como
[`v0.1.0-alpha.10`](https://github.com/Orisema/Orisema-Infrastructure/releases/tag/v0.1.0-alpha.10).
A primeira Beta concluiu a substituição controlada do menor subconjunto de
configuração aprovado e foi publicada como
[`v0.1.0-beta.1`](https://github.com/Orisema/Orisema-Infrastructure/releases/tag/v0.1.0-beta.1).

## Fase 0 — Fundação
- [x] Criar organização e repositório públicos.
- [x] Publicar manifesto e documentação inicial.
- [x] Escolher licença open source (Apache-2.0).
- [x] Definir mantenedores e decisões arquiteturais (ver [GOVERNANCE.md](GOVERNANCE.md) e [ADR 0001](docs/adr/0001-initial-governance.md)).

## Fase 1 — MVP
- [x] Definir esquema de manifesto YAML versionado.
- [x] Implementar comandos `validate`, `plan`, `deploy` e `status`.
- [x] Suportar Podman em um host Linux.
- [x] Adicionar testes automatizados e ambiente descartável de integração.

## Fase 2 — Operação — concluída em v0.1.0-alpha.5
- [x] Backup e restauração de configuração testados (#64).
- [x] Atualização controlada e rollback.
- [x] Diagnóstico e verificações de saúde.
- [x] Operação remota segura por SSH (#66, #68, #71).

### Alpha 4 — recuperação confiável

- [x] Auditar o journal `START` existente e preservar seu contrato.
- [x] Introduzir snapshots duráveis e uma máquina de estados para operações.
- [x] Detectar conflitos entre operações da mesma aplicação.
- [x] Integrar diagnóstico somente leitura à CLI.
- [x] Estruturar e revalidar evidências de ownership e recursos.
- [x] Definir verificação objetiva de saúde com timeout e falhas consecutivas.
- [x] Persistir política, observações e avaliações de saúde em `VERIFYING`.
- [x] Definir e persistir atomicamente a decisão pós-verificação elegível.
- [x] Conectar update à verificação e decisão durável após revalidação de
  ownership, journal de intenção e confirmação explícita (#56).
- [x] Conectar rollback manual somente após nova autorização e revalidação (#60).

Esta infraestrutura não retoma automaticamente update ou rollback. Operações
incompletas sempre exigem diagnóstico e intervenção explícita.

### Alpha 5 — atualização pública conservadora

- [x] Expor plano de update somente leitura e fail-closed.
- [x] Persistir intenção de update vinculada ao plano e à evidência observada.
- [x] Exigir confirmação explícita e revalidar ownership imediatamente antes
  de qualquer mutação.
- [x] Executar substituição de um serviço preservando a unidade anterior (#54).
- [x] Integrar verificação de saúde e decisão durável da Alpha 4 (#56).
- [x] Expor rollback manual somente com evidência revalidada (#60).

### Backup e restauração

- [x] Definir escopo, formato, integridade e modelo de segurança (#62).
- [x] Implementar backup journaled de configuração e histórico operacional (#64).
- [x] Implementar restore verificado somente em destino ausente (#64).
- [x] Validar corrupção, interrupção, concorrência e não sobrescrita em laboratório (#64).
- Dados persistentes permanecem fora do escopo até existir contrato separado de
  ownership, armazenamento e consistência.

### Conectividade remota independente (decisão arquitetural)

- [x] Implementar registry local e transporte SSH estrito com chaves externas (#66).
- [x] Rejeitar host keys desconhecidas/alteradas e limitar timeout/cancelamento (#66).
- [x] Construir ProxyJump validado, limitado e sem opções arbitrárias (#66).
- [x] Implementar SSH remoto seguro com autenticação por chave, verificação estrita da identidade do host, menor privilégio e auditoria (#68).
- [x] Aceitar hosts alcançáveis por redes privadas/VPN já existentes, sem exigir contas ou serviços da comunidade Orisema (#71).
- [x] Suportar bastion SSH/ProxyJump configurado pelo operador, sem provisionar infraestrutura central (#71).
- [x] Validar inspeção remota somente leitura antes de permitir mutações, incluindo ProxyJump, rota previamente disponível, perda de conexão e falha segura (#68, #71, #73).
- [x] Manter WireGuard, Tailscale, Headscale e equivalentes opcionais e administrados pelo usuário; nenhum produto específico ou CGNAT real é declarado validado (#71, #73).

**Princípio:** o Orisema Infrastructure funciona de maneira autônoma, sem dependência obrigatória de infraestrutura central, contas externas ou serviços hospedados pelo projeto. O Orisema não operará relay, VPN ou serviço de coordenação oficial. Atravessar NAT/CGNAT requer conectividade previamente estabelecida pelo operador (por VPN, proxy/bastion ou outro intermediário acessível); SSH isolado não garante esse acesso. Consulte [ADR 0002](docs/adr/0002-independent-connectivity.md).

## Alpha 6 — configuração segura para aplicações reais

- [x] Propor contrato de segredos por arquivo e providers `podman`/`file`, com
  modelo de ameaça e gates de implementação ([RFC-0002](docs/RFC-0002-secure-secrets.md), #77).
- [x] Implementar a base de `v1alpha3` sem alterar os contratos antigos (#79).
- [x] Introduzir provider API somente de metadados, sem transportar valores
  por planos, resultados, logs ou journals (#79).
- [x] Integrar o provider Podman, revalidar identidade e entregar por arquivo
  após testes práticos sem divulgação (#81).
- [x] Validar provider `file` contra permissões inseguras, links e corridas,
  usando staging transitório por descritor (#83).
- [x] Implementar ciclo de vida create/list/inspect/remove sem exibição ou
  exportação de conteúdo (#85).
- [x] Repetir o laboratório MixIdentity com credenciais artificiais e sem dados
  de produção.

O item de configuração não secreta e redes permanece intencionalmente separado:
ele é o próximo contrato de aplicações reais, não uma ampliação silenciosa do
gate de segredos da Alpha 6.

**Princípio:** segredo é referência externa e chega ao consumidor como arquivo
somente leitura em `/run/secrets`; nunca é valor inline ou variável de ambiente
no primeiro incremento.

## Alpha 7 — configuração pública e redes externas

- [x] Propor contrato `v1alpha4`, modelo de ameaça e gates para configuração
  explicitamente não secreta e redes Podman externas ([RFC-0003](docs/RFC-0003-public-config-and-external-networks.md), #92).
- [x] Implementar tipos e validação sem ampliar contratos antigos (#94).
- [x] Resolver e revalidar redes externas por identidade, sem lifecycle (#96).
- [x] Comparar drift de configuração pública e associações de rede sem revelar
  valores (#98).
- [x] Entregar configuração e redes no deploy por argumentos separados, com
  revalidação de identidade e sem lifecycle de recurso externo (#98).
- [x] Validar em Podman rootless e repetir o laboratório MixIdentity completo
  com dependências e dados artificiais (#100).

**Princípio:** configuração pública pode ser observada e nunca recebe garantia
de sigilo; redes são referências externas somente leitura até existir contrato
de lifecycle separado.

## Alpha 8 — atualização segura de aplicações configuradas

- [x] Definir intenção versionada, fingerprints e revalidação para update de
  serviços com bindings ([RFC-0004](docs/RFC-0004-configured-update-and-rollback.md), #105).
- [x] Permitir update de imagem preservando configuração pública, secrets e
  redes declarados, sem persistir valores.
- [x] Integrar verify e rollback à evidência de bindings, preservando a unidade
  anterior e mantendo recursos externos fora do lifecycle (#117).
- [x] Validar falhas e rollback em Podman rootless e no MixIdentity artificial
  isolado antes da release (#119).

**Princípio:** cada candidato recebe a configuração declarada completa e toda
identidade externa é revalidada; dúvida ou mudança entre fases falha fechado.

**Adiado:** rotação declarativa de configuração por substituição controlada não
fez parte da release. A Alpha 8 aceita somente drift exclusivo de imagem e
bloqueia mudanças de configuração; a expansão permanece planejada para a Beta.

## Alpha 9 — recuperação operacional e distribuição segura

- [x] Unificar checks de host, manifesto, bindings, runtime e journals em
  `orisema doctor` ([RFC-0005](docs/RFC-0005-operational-recovery-and-doctor.md),
  #124, #125).
- [x] Bloquear mutações conflitantes enquanto uma operação da aplicação estiver
  incompleta e oferecer recuperação explícita somente para estados suportados.
- [x] Assinar metadados de checksum, publicar provenance e verificar novamente
  os artefatos depois da publicação
  ([RFC-0006](docs/RFC-0006-signed-distribution-and-installer.md), #135).
- [x] Criar instalador auditável com versão explícita, destino privilegiado ou
  local e rollback da CLI em upgrade mal sucedido.
- [x] Validar interrupção, reboot, perda de SSH, instalação, upgrade e
  desinstalação em Ubuntu e Fedora AMD64.

**Princípio:** diagnóstico nunca autoriza mutação; evidência incompleta é
preservada e bloqueia. Instalação só substitui um binário utilizável depois de
autenticidade, integridade, versão e arquitetura terem sido verificadas.

## Alpha 10 — prontidão operacional

- [x] Exigir journal existente e admissão atômica em toda mutação local
  suportada, começando por `deploy`, `start` e `stop`
  ([RFC-0007](docs/RFC-0007-unified-local-mutation-journal.md), #145).
- [x] Consolidar o inventário da CLI e os limites operacionais
  ([inventário verificável](docs/CLI-INVENTORY.md), #146).
- [x] Cobrir falhas abruptas, reboot e esgotamento de disco em laboratórios
  reproduzíveis ([laboratório Alpha 10](docs/ALPHA10-FAILURE-LAB.md), #147).
- [x] Melhorar o próximo passo apresentado por `doctor` sem conceder autoridade
  de mutação ([contrato do CLI](docs/CLI.md#doctor), #148).
- [x] Publicar um caminho manual e um caminho orientado a agentes com o mesmo
  contrato de segurança ([manual e laboratórios](docs/OPERATOR-AGENT-LABS.md),
  #149).
- [x] Aplicar o gate de compatibilidade, upgrade e downgrade à release
  ([gate reproduzível](docs/ALPHA10-RELEASE-GATE.md), #150).

**Princípio:** toda mutação é uma operação durável admitida atomicamente;
automação e experiência de uso não podem contornar confirmação, ownership,
revalidação ou preservação de evidência.

O gate de release foi concluído em 6 de novembro de 2026 no commit
`3db74f1b090d31336555e80d0574feb6e484f755`. Consulte a
[auditoria da Alpha 10](docs/ALPHA10-AUDIT.md).

## Beta 1 — substituição controlada de configuração

- [x] Revisar o contrato e o modelo de ameaça antes de alterar o runtime
  ([RFC-0008](docs/RFC-0008-controlled-configuration-replacement.md), #164,
  #165).
- [x] Classificar drift elegível por tipos fechados, sem expor valores de
  secrets ou locators privados.
- [x] Vincular intenção, confirmação e admissão atômica ao mesmo plano.
- [x] Criar e verificar um candidato completo para o menor subconjunto
  aprovado, preservando a unidade anterior.
- [x] Exercitar interrupção, concorrência, troca de bindings e rollback manual
  em laboratório isolado.
- [x] Reconciliar documentação, compatibilidade e release somente depois das
  evidências no commit candidato.

**Fora do primeiro incremento:** dados persistentes, mutação remota, Docker,
multi-node, lifecycle de recursos externos e transação multi-serviço.

**Princípio:** entrar na Beta não significa prontidão para produção nem concede
compatibilidade automática a drift anteriormente bloqueado. A implementação
runtime permanece bloqueada até revisão humana da RFC.

O gate foi concluído em 13 de novembro de 2026 no commit
`f78cc1d218a3fe3b148263419db1d88d6b2b809c`. A publicação assinada, as
attestations, a reinstalação e os testes de upgrade/downgrade passaram no
[workflow 43435385528](https://github.com/Orisema/Orisema-Infrastructure/actions/runs/43435385528).
Consulte a [auditoria da Beta 1](docs/BETA1-AUDIT.md).

## Beta 2 — rotação segura de referências de secrets

- [x] Revisão humana da [RFC-0009](docs/RFC-0009-secret-reference-rotation.md) e do subconjunto Podman (#184).
- [x] Classificação de drift e plano somente leitura (#186).
- [x] Intenção v4 e autorização vinculadas às identidades observadas (#188).
- [x] Aplicação confirmada e preservação do container anterior (#190).
- [x] Verificação de saúde, decisão persistente e rollback manual (#192).
- [x] [Laboratórios](docs/BETA2-ROTATION-LAB.md) de concorrência, interrupção, troca de identidade e proteção de evidências (#194).
- [x] Alinhar o planejador e a intenção v4 ao [escopo aprovado](docs/BETA2-AUDIT.md#single-binding-scope) de um único vínculo de secret no serviço.
- [x] Exigir o gate da Beta 2 no fluxo de publicação e testar a atualização desde a Beta 1.
- [x] Publicar [v0.1.0-beta.2](https://github.com/Orisema/Orisema-Infrastructure/releases/tag/v0.1.0-beta.2) com autorização humana e [validar a distribuição](docs/BETA2-AUDIT.md) na #183.

**Adiado:** provider `file`, inclusão/remoção de mounts, mudança de target,
drift combinado, lifecycle de secrets, dados e múltiplos serviços.

**Princípio:** rotação significa trocar uma referência externa já criada; o
Orisema não lê, cria, atualiza, adota ou remove o valor durante a substituição.

## Fase 3 — Ecossistema
- [ ] Adaptadores para outros runtimes.
- [ ] Integração opcional com monitoramento.
- [ ] Guias de migração e contribuições comunitárias.

## Integrações opcionais — planejamento futuro

- [ ] Publicar RFC de contrato versionado para integrações, descoberta, autenticação, permissões e falha segura.
- [ ] Validar o contrato com serviço simulado antes de integrar outros projetos.
- [ ] Preservar a autonomia do Infrastructure: integrações não são requisito de instalação nem de release Alpha.

### Orisema Data (antigo RustDB)

- [ ] Avaliar o código atual do Orisema Data e definir contrato opcional de descoberta de instâncias e conexões.
- [ ] Iniciar por PostgreSQL com leitura e diagnóstico, sem exposição pública automática.
- [ ] Separar responsabilidades: Infrastructure gerencia o ciclo de vida de contêineres; Data gerencia conexões e lógica de banco.
- [ ] Exigir proteção de credenciais, menor privilégio, auditoria e comportamento fail-closed.
- [ ] Evoluir depois para outros bancos e editor SQL; backups somente após projeto e testes específicos.

**Fora do escopo inicial:** Gera Base, integração obrigatória, editor SQL completo e provisionamento irrestrito.
