# Trace — features congeladas até o primeiro cliente pagante

**Decisão 2026-11-30.** Estas features existem ou foram planejadas, mas estão
**fora do roadmap ativo**. Não recebem trabalho novo, novos backends nem
documentação de suporte até que haja o primeiro cliente pagante e a superfície
de suporte caiba em uma pessoa.

| Feature | Estado atual | Motivo do freeze |
|---------|--------------|------------------|
| Multi-region / replicação | planejado (control-plane only) | Sem backend de replicação; custo de operação alto |
| Anomaly detection "ML" | DB-backed, ML pendente | Sem sinal real de cliente; risco de feature vazia |
| Fleet digital twin | planejado | Especulativo |
| AI-powered postmortems / Memorial wall | DB-backed / template | Não é o wedge de venda |
| Soundboard para incidentes | implementado | Distração do core |
| Custom dashboards (drag-and-drop) | planejado | Superfície de UI grande |
| WebSocket real-time streaming | planejado | Não bloqueia MVP |
| Filas Redis / NATS / Cloudflare | implementadas | **Fica apenas Postgres** como backend ativo |
| Novos transportes | planejado | Nenhum cliente pediu |
| API v2 / GraphQL | planejado | API v1 atende ao piloto |
| Compliance reporting (SOC2/ISO) | planejado | Depende de programa de compliance real |
| Cross-project analytics | DB-backed | Secundário |

## Critério de reentrada

Uma feature volta ao roadmap ativo quando há **cliente pagante nomeado** que a
pede, com evidência de que o core (ingest → fingerprint → symbolication → UI,
tenancy, auth, billing) já está estável. Registrar o cliente e a evidência neste
arquivo antes de reabrir.

Ver também `laststate/docs/POSITIONING.md` (SKU tree) e o ledger interno `O4`.
