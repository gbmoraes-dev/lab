# worker-lab

Laboratório para praticar como subir e descer um worker por equipamento no Kubernetes (kind).

- **worker** (`cmd/worker`): roda dentro de cada pod e gera log ao iniciar, a cada intervalo
  e ao parar.
- **orchestrator** (`cmd/orchestrator`): roda na sua máquina e mantém o cluster igual ao
  `data/equipments.json`.
- **generator** (`cmd/generator`): roda na sua máquina e altera o `data/equipments.json` em
  passos, para simular workers subindo e descendo.

```
generator (opcional)
    |
    v
data/equipments.json -> orchestrator -> um Deployment por equipamento -> worker
```

## Requisitos

Go 1.27, Docker, kind e kubectl. O Task e o Air vêm com o projeto (`go tool`).

## Primeira execução

```sh
cp .env.example .env.local        # só se você ainda não tiver; já vem com os valores padrão
go tool task k8s:cluster          # cria o cluster, se não existir, com a pasta de logs ligada
go tool task k8s:deploy           # imagem, namespace, configuração e volume de logs
go tool task k8s:orchestrator     # deixe rodando em um terminal próprio
```

Os equipamentos vêm desligados. Com o orquestrador rodando, ligue todos com
`go tool task k8s:up`.

Se você já tinha um cluster `replan` criado sem o `kind.yaml`, os logs dos pods não aparecem em
`logs/workers`. Apague e crie de novo (isso remove tudo o que houver no cluster):

```sh
kind delete cluster --name replan
go tool task k8s:cluster
go tool task k8s:deploy
```

Todos os comandos das tarefas e do orquestrador usam o contexto `kind-replan` e o namespace
`worker-lab`, mesmo que o seu terminal esteja em outro.

## Uso no dia a dia

Com o orquestrador rodando, edite o `data/equipments.json`:

```json
{"equipment": "psa-01", "interval": "5s", "enabled": true}
```

| Para | Faça |
|---|---|
| ligar ou desligar um worker | altere o `enabled` dele |
| ligar ou desligar todos | `go tool task k8s:up` / `go tool task k8s:down` |
| adicionar um equipamento | acrescente uma linha |
| apagar um worker | remova a linha dele |
| mudar a frequência dos logs | altere o `interval` |

O `up` e o `down` só editam o arquivo. Sem o orquestrador, nada muda no cluster.

## Gerador de inputs

Com o orquestrador rodando, em outro terminal:

```sh
go tool task k8s:generate
```

A cada passo ele altera de 1 a 5 equipamentos no `data/equipments.json` (liga, desliga ou muda o
intervalo) e o orquestrador aplica. O que mudou aparece no log, que também vai para
`logs/generator.log`.

| Variável | Padrão | Efeito |
|---|---|---|
| `GENERATOR_STEPS` | `10` | quantidade de passos |
| `GENERATOR_INTERVAL` | `10s` | tempo entre os passos (use mais que os 3s do orquestrador) |
| `GENERATOR_SEED` | `1` | mesma semente e mesmo arquivo inicial geram a mesma sequência |

```sh
GENERATOR_SEED=7 GENERATOR_STEPS=20 go tool task k8s:generate
```

O gerador **sobrescreve** o arquivo e o deixa no estado do último passo.

## Onde ficam os logs

| Arquivo | De quem |
|---|---|
| `logs/orchestrator.log` | orquestrador |
| `logs/generator.log` | gerador |
| `logs/worker.log` | `run` e `dev` |
| `logs/worker-docker.log` | `docker:run` |
| `logs/workers/psa-NN.log` | pods no kind |

Os pods gravam num PVC. O `kind.yaml` liga um diretório do nó à pasta `logs/workers`, e o
`k8s/volume.yaml` aponta o volume do PVC para ele. O `volume.yaml` só vale para o laboratório:
em outro ambiente, troque apenas o volume.

## Acompanhando

```sh
go tool task k8s:status      # deployments e pods
go tool task k8s:logs        # logs ao vivo dos workers ligados
go tool task k8s:log-files   # últimas linhas de cada arquivo de log (append only)
```

O orquestrador loga `started` (com a contagem de ligados e desligados) e depois uma linha por
mudança: `created`, `enabled`, `disabled`, `updated` ou `removed`. Ele fica em silêncio quando
nada muda, e também grava em `logs/orchestrator.log`.

Os eventos do worker são `started`, `heartbeat`, `stopped` e `failed`.

## Configuração

Por equipamento, no `data/equipments.json`: `interval` e `enabled`.

Para todos os workers, no `k8s/configmap.yaml` (rode `go tool task k8s:deploy` depois de mudar):

| Variável | Efeito |
|---|---|
| `FAIL_AFTER` | o worker sai com erro depois desse tempo (`0s` desliga) |
| `STARTUP_DELAY` | o worker espera esse tempo antes de iniciar |

## Como testar

Com o orquestrador rodando, confira cada caso:

| Teste | Passos | Esperado |
|---|---|---|
| subir todos | `go tool task k8s:up` | 15 pods `Running` |
| descer todos | `go tool task k8s:down` | nenhum pod, deployments em `0/0` |
| só um | com todos desligados, `enabled: true` no `psa-07` | só o `psa-07` roda |
| recuperação | `kubectl --context kind-replan -n worker-lab delete deploy worker-psa-07` | ele é criado de novo |
| arquivo quebrado | salve um JSON inválido | o orquestrador loga `failed` e nada é apagado |
| reinício | `go tool task k8s:restart` | pods e `worker_id` novos, mesmos arquivos de log |
| falha | `FAIL_AFTER: 20s` no ConfigMap e deploy | os pods logam `failed` e o Kubernetes os reinicia |

Depois do teste de falha, volte o `FAIL_AFTER` para `0s` e faça o deploy de novo.

## Rodando o worker sem Kubernetes

```sh
go tool task dev        # recarga automática
go tool task run        # roda uma vez
go tool task docker:run # em um container
go tool task check      # formatação e análise
```

## Depois de mudar o código do worker

```sh
go tool task k8s:deploy
```

## Limpeza

O `go tool task k8s:down` desliga os workers e mantém os logs. Apagar o namespace, o PVC ou o
cluster também mantém os arquivos em `logs/workers`.

Depois de apagar o namespace ou o PVC, rode `go tool task k8s:deploy`: ele remove o volume que
ficou solto e cria os dois de novo.
