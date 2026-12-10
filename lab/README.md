# worker-lab

Demonstração de como controlar o ciclo de vida de um worker por equipamento no Kubernetes
(kind): cadastrar, ligar, desligar, remover e acompanhar o status por uma página.

```
navegador ──> api ──> postgres
               ^ |
      desejado | | status
               | v
          orchestrator ──> Kubernetes ──> um Deployment por equipamento ──> worker
```

| Parte | Onde roda | O que faz |
|---|---|---|
| **api** (`cmd/api`) | pod em `worker-system` | página, cadastro e pedidos de ligar e desligar |
| **postgres** | pod em `worker-system` | guarda os equipamentos, o que deve rodar e o último status |
| **orchestrator** (`cmd/orchestrator`) | pod em `worker-system` | deixa o cluster igual ao banco e devolve o status |
| **worker** (`cmd/worker`) | um pod por equipamento em `worker-lab` | gera logs e responde `/ready` e `/live` |
| **generator** (`cmd/generator`) | sua máquina | envia uma sequência de pedidos à API |

Só o orquestrador acessa o Kubernetes, com uma `ServiceAccount` limitada a Deployments, Pods e
logs de Pods (somente leitura) do namespace `worker-lab`. A API só acessa o banco e repassa os
logs que o orquestrador lê.

## Requisitos

Go 1.27, Docker, kind, kubectl, curl e openssl. O Task e o Air vêm com o projeto (`go tool`).

## Primeira execução

```sh
cp .env.example .env.local   # só se você ainda não tiver
go tool task k8s:cluster     # cria o cluster, se não existir
go tool task k8s:deploy      # imagens, segredos, banco, API, orquestrador e workers
```

Abra http://localhost:8080. Os 15 equipamentos iniciais vêm desligados.

Se você já tinha um cluster `replan` criado com uma versão anterior, a página não abre e os logs
não aparecem. Apague e crie de novo (isso remove tudo o que houver no cluster):

```sh
kind delete cluster --name replan
go tool task k8s:cluster
go tool task k8s:deploy
```

As tarefas usam sempre o contexto `kind-replan`, mesmo que o seu terminal esteja em outro.
A senha do banco e o token do orquestrador são gerados no primeiro deploy e ficam só no cluster.

## Roteiro de demonstração

1. **Cadastrar** `psa-16` na página: aparece como desligado.
2. **Ligar** o `psa-16`: pendente → subindo → rodando.
3. **Ligar todos** e acompanhar a coluna de status.
4. **Recuperação:** apague um worker por fora e veja ele voltar:
   `kubectl --context kind-replan -n worker-lab delete deploy worker-psa-07`
5. **Remover** o `psa-16` (dois cliques): o Deployment some.
6. **Desligar todos.**

| `status` na API | Na página | Significado |
|---|---|---|
| `stopped` | desligado | sem pod |
| `pending` | pendente | pedido gravado, o orquestrador ainda não tratou |
| `starting` | subindo | o pod ainda não passou na checagem `/ready` |
| `running` | rodando | o worker está pronto |
| `failing` | falhando | o pod saiu com erro ou não consegue subir (veja o motivo) |
| `stopping` | desligando | o pod ainda está encerrando |

Se o orquestrador parar de responder, a página avisa, porque o status mostrado fica velho.

## API

```sh
curl localhost:8080/equipments                 # lista com status
curl localhost:8080/equipments/psa-07          # um equipamento
curl -X POST localhost:8080/equipments -d '{"id":"psa-16","interval":"3s"}'
curl -X PATCH localhost:8080/equipments/psa-16 -d '{"interval":"10s"}'
curl -X PATCH localhost:8080/equipments/psa-16 -d '{"id":"psa-17","interval":"3s"}'
curl -X POST localhost:8080/equipments/psa-16/start
curl -X POST localhost:8080/equipments/psa-16/stop
curl -X DELETE localhost:8080/equipments/psa-16
```

O `PATCH` aceita `id` (o nome), `interval` ou os dois. Mudar qualquer um recria o worker com os
novos parâmetros. Renomear remove o Deployment antigo e cria o novo, que começa um novo arquivo de
log; o arquivo do nome antigo fica no volume. Um nome já cadastrado responde 409.
Na página, o botão **Editar** abre um diálogo com os dois campos.

`POST /equipments/start` e `/stop` ligam e desligam todos (`go tool task k8s:up` e `k8s:down`).
As rotas `/internal/*` são usadas pelo orquestrador e exigem o token. As demais não têm login,
por isso a porta só é aberta na sua máquina (`127.0.0.1`).

## Gerador de inputs

```sh
go tool task k8s:generate
```

A cada passo ele altera de 1 a 5 equipamentos (liga, desliga ou muda o intervalo) pela API.

| Variável | Padrão | Efeito |
|---|---|---|
| `GENERATOR_STEPS` | `10` | quantidade de passos |
| `GENERATOR_INTERVAL` | `10s` | tempo entre os passos |
| `GENERATOR_SEED` | `1` | mesma semente e mesmo estado inicial geram a mesma sequência |

## Logs

| Onde | De quem |
|---|---|
| `go tool task k8s:logs:api` | API (stdout do pod) |
| `go tool task k8s:logs:orchestrator` | orquestrador (stdout do pod) |
| `logs/workers/psa-NN.log` | workers no kind, arquivo append only |
| `go tool task k8s:logs` | workers ligados, ao vivo |
| `logs/generator.log` | gerador |
| `logs/worker.log`, `logs/worker-docker.log` | `run`, `dev` e `docker:run` |

Na página, o botão **Logs** de cada equipamento abre um painel com as últimas 200 linhas do pod e
segue o log ao vivo. Há a opção de ver a execução anterior do contêiner, útil para entender um
`failing`. Se o pod não existe ou está subindo, o painel avisa e tenta de novo sozinho.

```
navegador --SSE--> api --> orchestrator --> API do Kubernetes (pods/log)
```

Em `GET /equipments/{id}/logs` (`?tail=200&previous=false`) a API devolve *Server-Sent Events*:
cada linha do log vira um evento. Uma API de verdade com login e logs de planta exigiria controle
de acesso aqui, e o caminho de produção seria consultar o Loki em vez do pod.

Os workers gravam num PVC. O `kind.yaml` liga um diretório do nó à pasta `logs/workers`, e o
`k8s/workers/volume.yaml` aponta o volume para ele. Isso só vale para o laboratório.

Eventos do worker: `started`, `heartbeat`, `stopped`, `failed`. Do orquestrador: `created`,
`enabled`, `disabled`, `updated`, `removed`, `failed`.

## Configuração dos workers

Por equipamento: o intervalo, pela API. Para todos, no `k8s/workers/configmap.yaml`
(rode `go tool task k8s:deploy` depois de mudar):

| Variável | Efeito |
|---|---|
| `FAIL_AFTER` | o worker sai com erro depois desse tempo (`0s` desliga) |
| `STARTUP_DELAY` | o worker espera esse tempo antes de ficar pronto |

## Testes

```sh
go tool task check   # formatação, análise e testes
```

O teste do banco só roda com `TEST_DATABASE_URL` apontando para um PostgreSQL.

## Rodando o worker sem Kubernetes

```sh
go tool task dev          # recarga automática
go tool task run          # roda uma vez
go tool task docker:run   # em um container
```

## Limpeza

`go tool task k8s:down` desliga os workers e mantém o cadastro e os logs. Apagar o cluster apaga
o banco, e os arquivos em `logs/workers` continuam.

## O que falta para produção

Login e permissões de usuário, orquestrador com redundância, migrações de banco versionadas,
tópicos Kafka e coletores de cada equipamento, registry e pipeline das imagens e a convivência
com o ArgoCD.
