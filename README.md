# Orisema Infrastructure

> Uma ideia nasce. Muitas mãos a fazem crescer.

Projeto comunitário para simplificar a implantação, atualização, diagnóstico e recuperação de aplicações em servidores Linux.

**Status:** protótipo experimental com CLI funcional para Podman; ainda não está pronto para produção.

**Aviso:** o Orisema Infrastructure está em desenvolvimento experimental e não
é recomendado para ambientes de produção.

A Beta 2 permite trocar uma referência externa de secret em um serviço
com um único vínculo Podman. A operação pode interromper o serviço. Use apenas em laboratório descartável.
Consulte a [auditoria](docs/BETA2-AUDIT.md), a [matriz de testes](docs/BETA2-ROTATION-LAB.md)
e os [critérios de liberação](docs/BETA2-RELEASE-GATE.md).

## Objetivos

- Implantação declarativa e verificável de aplicações em contêineres.
- Podman como primeiro runtime, com arquitetura extensível.
- Plano de mudanças antes da execução e segurança por padrão.
- Backup/restauração de configuração, rollback de aplicação e inspeção SSH
  conservadores; observabilidade ampliada permanece futura.
- Software livre, documentação acessível e governança comunitária.

## Documentação

- [Manifesto](MANIFESTO.md)
- [Arquitetura proposta](docs/ARCHITECTURE.md)
- [Roadmap](ROADMAP.md)
- [Como contribuir](CONTRIBUTING.md)
- [Governança](GOVERNANCE.md)
- [Segurança](SECURITY.md)
- [Changelog](CHANGELOG.md)
- [Limitações conhecidas](docs/KNOWN_LIMITATIONS.md)
- [Contrato de manifesto da Alpha 2](docs/MANIFEST-V1ALPHA2.md)
- [Contrato parcial de manifesto da Alpha 6](docs/MANIFEST-V1ALPHA3.md)
- [Contrato parcial de manifesto da Alpha 7](docs/MANIFEST-V1ALPHA4.md)
- [Proposta de segredos seguros da Alpha 6](docs/RFC-0002-secure-secrets.md)
- [Proposta de configuração pública e redes da Alpha 7](docs/RFC-0003-public-config-and-external-networks.md)
- [Proposta de update e rollback configurados da Alpha 8](docs/RFC-0004-configured-update-and-rollback.md)
- [Proposta de substituição controlada de configuração da Beta 1](docs/RFC-0008-controlled-configuration-replacement.md)
- [Contrato de rotação de referências de secrets da Beta 2](docs/RFC-0009-secret-reference-rotation.md)
- [Laboratório de update e rollback da Alpha 3](docs/CONTROLLED-UPDATE-LAB.md)
- [Backup e restauração de configuração](docs/BACKUP-RESTORE-DESIGN.md)
- [Transporte SSH estrito](docs/SSH.md)
- [Projeto de recuperação confiável da Alpha 4](docs/ALPHA4-RECOVERY-DESIGN.md)
- [Plano somente leitura de update da Alpha 5](docs/ALPHA5-UPDATE-PLAN.md)
- [Instalação e verificação de releases](docs/INSTALLATION.md)
- [Quick start em host Linux descartável](docs/QUICKSTART.md)
- [Compatibilidade e comandos suportados](docs/COMPATIBILITY.md)
- [Inventário operacional verificável da CLI](docs/CLI-INVENTORY.md)
- [Gate de compatibilidade e release da Alpha 10](docs/ALPHA10-RELEASE-GATE.md)
- [Gate de compatibilidade e release da Beta 1](docs/BETA1-RELEASE-GATE.md)
- [Manual do mantenedor](docs/MAINTAINER-MANUAL.md)
- [Laboratórios equivalentes para operador e agente](docs/OPERATOR-AGENT-LABS.md)
- [Auditoria de conclusão da Fase 2](docs/PHASE2-AUDIT.md)
- [Auditoria de conclusão da Alpha 6](docs/ALPHA6-AUDIT.md)
- [Auditoria de conclusão da Alpha 7](docs/ALPHA7-AUDIT.md)
- [Auditoria de conclusão da Alpha 8](docs/ALPHA8-AUDIT.md)
- [Auditoria de conclusão da Alpha 9](docs/ALPHA9-AUDIT.md)
- [Auditoria e evidências da Alpha 10](docs/ALPHA10-AUDIT.md)
- [Auditoria de fonte da Beta 1](docs/BETA1-AUDIT.md)
- [Laboratório de candidato de configuração pública da Beta 1](docs/BETA1-PUBLIC-CONFIG-LAB.md)
- [Laboratórios Fedora 43/45 da Alpha 8](docs/ALPHA8-FEDORA-LAB.md)

## Versão do binário

Builds locais não exigem metadados externos e se identificam como builds de
desenvolvimento:

```sh
go build -o orisema ./cmd/orisema
./orisema version
```

O [pré-release v0.1.0-beta.2](https://github.com/Orisema/Orisema-Infrastructure/releases/tag/v0.1.0-beta.2)
distribui binários para Linux AMD64 e Linux ARM64. Podman
em Linux é o único runtime suportado inicialmente; Docker, Windows e macOS não
têm suporte oficial nesta etapa. Consulte as diferenças entre alvos compilados
e plataformas efetivamente testadas em
[Instalação](docs/INSTALLATION.md).

## Quick start

Em um host Linux descartável com Podman, siga o
[quick start revisável](docs/QUICKSTART.md). Ele começa por `validate` e `plan`,
exige confirmação explícita antes de criar o contêiner e termina com limpeza
manual baseada nos labels de ownership. Não execute o laboratório em um host de
produção.

## Licença

Distribuído sob a [Apache License 2.0](LICENSE). Contribuições devem respeitar a licença e os direitos de terceiros.

A Orisema é independente da Mix Fiscal e não incorpora materiais internos ou proprietários de terceiros.
