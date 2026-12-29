# Sussurium --- Instruções para o Claude Code

> Contexto permanente do projeto. Leia este arquivo antes de planejar ou
> implementar qualquer alteração. Mantenha este documento conciso e
> atualizado quando decisões arquiteturais forem efetivamente alteradas.

## 1. Visão do projeto

**Sussurium** é uma plataforma web de chat aleatório 1:1, sem cadastro
tradicional, e-mail, telefone ou verificação de identidade civil.
Usuários são conectados automaticamente a outras pessoas disponíveis e
podem recuperar o histórico das conversas posteriormente.

Pilares: - **Anonimato perante outros usuários:** identidade pseudônima
e criptográfica, sem perfil civil. - **Comunicação em tempo real:**
WebSocket no navegador e gRPC na comunicação interna. - **Privacidade:**
criptografia ponta a ponta (E2EE); o servidor armazena e encaminha
apenas envelopes cifrados. - **Persistência:** histórico cifrado no
PostgreSQL; chaves privadas permanecem sob controle do usuário.

Não prometa anonimato absoluto: infraestrutura pode observar metadados
como IP, horários e duração das conexões. Minimizar coleta, logs e
retenção.

## 2. Decisões arquiteturais

  -----------------------------------------------------------------------
  Área                                Decisão
  ----------------------------------- -----------------------------------
  Backend                             Go

  Frontend                            Next.js + TypeScript

  Criptografia no cliente             Web Crypto API

  Transporte navegador ↔ backend      WebSocket sobre TLS (`wss://`)

  Comunicação interna                 gRPC sobre HTTP/2

  Contratos                           Protocol Buffers (`.proto`)

  Estado temporário                   Redis

  Persistência                        PostgreSQL

  Execução local                      Docker Compose para dependências

  Arquitetura inicial                 Monólito modular; separar
                                      processos/serviços somente quando
                                      necessário

  Acesso a dados                      SQL explícito, Repository; **não
                                      usar ORM**

  WebSocket no Go                     `github.com/coder/websocket`

  Segurança do frontend               CSP rígida desde o início (sem
                                      `unsafe-inline`/`unsafe-eval` em
                                      produção, `connect-src` restrito
                                      ao gateway)
  -----------------------------------------------------------------------

O navegador não deve depender de gRPC bidirecional convencional.
WebSocket é a interface externa; gRPC é usado entre componentes backend.
gRPC-Web não é necessário no MVP.

## 3. Identidade e criptografia

### Identidade

-   Não existe conta tradicional. Cada instalação/navegador cria uma
    identidade pseudônima persistente.
-   O cliente gera as chaves; a chave privada nunca é enviada ao
    backend.
-   O backend armazena identificadores pseudônimos, chaves públicas e
    fingerprints.
-   A posse da chave privada deve ser demonstrada por desafio
    criptográfico (proof of possession), não por um `sender_id`
    declarado pelo cliente.
-   A identidade é persistente entre sessões; isso é pseudonimato, não
    anonimato absoluto.
-   Mudanças de chave devem gerar alerta. A chave pública inicial não é
    automaticamente confiável: oferecer comparação de fingerprint por
    canal externo.

### Algoritmos definidos para a primeira versão

-   RSA-2048 OAEP com SHA-256: proteger chaves simétricas.
-   RSA-2048 PSS com SHA-256: assinatura digital.
-   AES-256-GCM: cifrar cada mensagem.
-   SHA-256: fingerprints e operações de hash.
-   Chaves distintas para criptografia e assinatura. Nunca reutilizar o
    mesmo par RSA para ambos os usos.

RSA não deve cifrar mensagens diretamente. Para cada mensagem, gerar uma
chave AES aleatória e um nonce exclusivo. Cifrar o conteúdo com
AES-256-GCM e encapsular a chave AES separadamente para cada
participante autorizado (remetente e destinatário), usando a chave
pública RSA-OAEP de cada um. Assim, ambos podem recuperar o histórico.

A assinatura deve cobrir uma representação canônica e versionada do
envelope, incluindo os campos relevantes (por exemplo: versão, IDs,
sala, remetente, destinatários, sequência, nonce e ciphertext).
**Canonicalização decidida: RFC 8785 (JSON Canonicalization Scheme,
JCS).**

**Sequência vs. assinatura (decidido):** o cliente gera e assina um
`message_id` único (UUID) e um contador próprio por remetente/sala. A
sequência da sala (`room_seq`) é atribuída pelo servidor e fica **fora**
da assinatura; serve para ordenação/paginação. Detecção de replay e
duplicidade usa `message_id` + contador assinado. O servidor pode
validar assinatura usando a chave pública registrada, mas isso não
substitui a verificação de identidade da chave.

### Limitações e cuidados

-   RSA-2048 não oferece forward secrecy. Comprometimento futuro da
    chave privada pode expor mensagens antigas cujas chaves AES foram
    encapsuladas com essa chave.
-   Documentar essa limitação. Não implementar algoritmos criptográficos
    próprios; usar Web Crypto API e bibliotecas consolidadas.
-   E2EE não protege contra JavaScript frontend adulterado servido pelo
    próprio servidor, XSS ou comprometimento do dispositivo.
-   A chave privada fica no navegador, preferencialmente em IndexedDB
    usando material não exportável quando possível. Para recuperação em
    outro dispositivo, implementar backup exportável protegido por senha
    derivada com Argon2id e AES-256-GCM. A senha/segredo de recuperação
    nunca é enviado ao servidor.
-   **Fluxo de geração + backup (decidido):** gerar os pares como
    exportáveis, produzir imediatamente o backup cifrado, e então
    reimportar as chaves privadas como **não exportáveis** para
    armazenamento no IndexedDB. O material exportável não deve
    permanecer em memória/armazenamento após o backup.
-   Biblioteca para Argon2id (não existe na Web Crypto API): decisão
    adiada para o marco de criptografia.
-   Sem chave privada ou backup, histórico cifrado é irrecuperável. Não
    criar chave mestra de recuperação no servidor.
-   Tratar rotação, revogação e versionamento de chaves explicitamente.

## 4. Fluxos funcionais

### Matchmaking aleatório 1:1

1.  Cliente conecta ao Gateway e prova posse da identidade.
2.  Cliente solicita `matchmaking.find`.
3.  Matchmaking coloca identidade/conexão na fila.
4.  Dois participantes disponíveis são reservados atomicamente.
5.  Serviço cria sala e notifica ambos.
6.  Clientes trocam/confirmam dados públicos e estado de confiança das
    chaves.
7.  Sala passa para `active`.

Regras: - Uma identidade/conexão não pode estar em mais de uma fila ou
sala ativa simultaneamente. - Nunca pare uma pessoa consigo mesma. -
Cancelamento deve ser idempotente e rápido. - Desconexões e reservas
expiradas devem ser tratadas com TTL. - Operações de pareamento devem
ser atômicas (por exemplo, script Lua no Redis ou mecanismo
equivalente). - Não confiar em IDs enviados pelo cliente sem vincular a
conexão à identidade autenticada criptograficamente.

### Mensagens e histórico

-   Cliente cifra e assina antes de enviar.
-   Gateway encaminha envelope; backend valida autorização, formato,
    limites, assinatura e duplicidade conforme política.
-   Persistir ciphertext, nonce, assinatura, metadados mínimos e
    envelopes da chave AES para os participantes.
-   Destinatário valida assinatura e autenticação GCM antes de exibir o
    texto.
-   Histórico é paginado, autorizado por participação na sala e entregue
    cifrado.
-   IDs únicos e sequência por sala ajudam a detectar duplicação/replay
    e ordenar mensagens.
-   `typing` e presença são efêmeros; não precisam ser persistidos.
-   **Encerramento de conversa (decidido):** quando um participante
    encerra, a sala passa para `closed` e ambos são notificados. A
    interface exibe um botão para voltar ao início e iniciar nova busca
    por outro anônimo. A conversa encerrada **permanece salva** e
    acessível no histórico de cada participante (a partir do marco de
    persistência; no marco 1, em memória, nada é persistido). Não apagar
    histórico automaticamente.

### Identidade da conexão antes do marco de identidade

Até o marco 3, cada conexão WebSocket recebe um **ID de sessão efêmero
gerado pelo servidor** (aleatório, não reaproveitável). O cliente nunca
declara o próprio ID. No marco 3 esse mecanismo é substituído pela
identidade pseudônima com proof of possession.

## 5. Componentes e responsabilidades

-   **Web app:** interface, estado de sessão, WebSocket e experiência do
    usuário.
-   **Crypto/Identity client:** geração/uso de chaves, cifragem,
    assinatura, verificação, fingerprints e backup.
-   **Realtime Gateway:** conexões WebSocket, validação de protocolo,
    autenticação da conexão, limites e roteamento; não concentrar regras
    de negócio.
-   **Matchmaking:** fila e pareamento aleatório.
-   **Room:** criação, participantes, estado e autorização da sala.
-   **Messaging:** validação do envelope, persistência cifrada,
    histórico e distribuição.
-   **Identity:** registro de chaves públicas, proof of possession,
    consulta, rotação e revogação.
-   **Redis:** fila, presença, conexões/roteamento entre instâncias, TTL
    e Pub/Sub quando apropriado.
-   **PostgreSQL:** identidades pseudônimas, chaves
    públicas/versionadas, salas, participantes, mensagens cifradas e
    envelopes de chave.

Começar como **monólito modular Go**, com interfaces internas claras.
Extrair serviços em processos gRPC independentes somente quando houver
motivo concreto. Ainda assim, definir contratos `.proto` para aprender e
preparar a evolução, sem criar microsserviços prematuramente.

## 6. Modelo de dados conceitual

Entidades iniciais: - `users` (identidades pseudônimas persistentes; não
são contas civis) - `crypto_keys` (chaves públicas de criptografia e
assinatura, fingerprint, versão, criação/revogação) - `rooms` -
`room_participants` - `messages` (ciphertext, nonce, signature,
sequência, timestamps e metadados mínimos) - `message_key_envelopes`
(chave AES encapsulada para cada chave/participante autorizado)

Criar índices para consultas por sala, remetente, data e sequência;
unicidade para `(room_id, sequence)` conforme estratégia de sequência.
Definir FKs, constraints, índices e migrations versionadas.

**Não usar ORM.** Escrever SQL explícito e parametrizado, com camada
Repository responsável por consultas e persistência. Nunca concatenar
entrada do usuário em SQL.

Redis guarda estado efêmero; PostgreSQL é a fonte de verdade do
histórico.

## 7. Protocolo WebSocket

Usar envelope versionado, por exemplo:

``` json
{
  "event": "message.send",
  "version": 1,
  "request_id": "uuid",
  "payload": {}
}
```

Eventos iniciais: - `identity.register` - `matchmaking.find` -
`matchmaking.cancel` - `matchmaking.found` - `room.join` -
`room.leave` - `message.send` - `message.received` - `presence.update` -
`typing.update` - `connection.ping`

Padronizar erros, validação de payload, limites de tamanho, timeouts,
heartbeat, reconexão, idempotência e versionamento. JSON pode ser usado
no MVP; avaliar frames binários/Protobuf somente depois de medir
necessidade.

## 8. gRPC e Protocol Buffers

Serviços/contratos previstos: - `IdentityService`: `RegisterIdentity`,
`GetPublicKey`, `RotateKeys`, `RevokeKey` - `MatchmakingService`:
`FindPartner`, `CancelSearch`, `GetMatchStatus` - `RoomService`:
`CreateRoom`, `JoinRoom`, `LeaveRoom`, `GetRoom` - `MessagingService`:
`SendMessage`, `GetHistory`, `StreamMessages`

Estudar os quatro padrões gRPC: Unary, Server Streaming, Client
Streaming e Bidirectional Streaming. Usar cada padrão quando fizer
sentido; não introduzir streaming apenas para replicar o WebSocket
externo.

Comunicação interna protegida por TLS/mTLS, autenticação de serviço,
timeouts e cancellation via `context.Context`.

## 9. Estrutura sugerida do repositório

``` text
sussurium/
├── apps/
│   └── web/
│       ├── app/
│       ├── components/
│       ├── hooks/
│       └── src/
│           ├── websocket/
│           ├── crypto/
│           └── identity/
├── backend/
│   ├── cmd/
│   │   ├── gateway/
│   │   └── services/
│   ├── internal/
│   │   ├── gateway/
│   │   ├── matchmaking/
│   │   ├── room/
│   │   ├── messaging/
│   │   ├── identity/
│   │   └── infrastructure/
│   │       ├── postgres/
│   │       ├── redis/
│   │       ├── grpc/
│   │       └── config/
│   ├── migrations/
│   ├── tests/
│   │   ├── integration/
│   │   └── load/
│   ├── go.mod
│   └── go.sum
├── proto/
│   ├── identity/v1/
│   ├── matchmaking/v1/
│   ├── room/v1/
│   └── messaging/v1/
├── deployments/
│   └── compose.yaml
├── docs/
│   ├── architecture/
│   ├── security/
│   └── decisions/
├── scripts/
├── .env.example
├── Makefile
└── README.md
```

Ajustar a estrutura ao código real, sem criar diretórios vazios ou
abstrações sem uso.

## 10. Roadmap --- desenvolver em baby steps

Não implementar todas as tecnologias simultaneamente. Cada marco deve
ser pequeno, testável e funcional.

1.  **Fundação:** monorepo, app Go, Next.js, WebSocket, conexão entre
    dois clientes e chat em memória.
2.  **Matchmaking:** fila, pareamento atômico, salas, presença,
    cancelamento e reconexão. Introduzir Redis.
3.  **Identidade:** geração RSA no navegador, registro de chaves
    públicas, proof of possession e fingerprints.
4.  **E2EE:** AES-256-GCM, RSA-OAEP, RSA-PSS, envelopes para ambos os
    participantes e validação de assinatura.
5.  **Persistência:** PostgreSQL, migrations, histórico cifrado,
    paginação e backup/restauração de identidade.
6.  **gRPC:** `.proto`, geração de código, serviços internos e padrões
    de streaming.
7.  **Escala e produção:** múltiplas instâncias, Pub/Sub,
    observabilidade, testes de carga, hardening e deploy.

**Primeiro milestone:** somente Go + WebSocket + Next.js + matchmaking
em memória. Não introduzir PostgreSQL, Redis, gRPC ou RSA antes de o
chat básico funcionar e estar testado.

## 11. Testes e qualidade

Para cada nova feature, criar **pelo menos cinco cenários de testes de
integração** relevantes. Não limitar os testes a casos felizes.

Cobrir, conforme aplicável: - pareamento simultâneo sem duplicidade; -
cancelamento e desconexão; - reconexão e expiração; - autorização de
sala; - assinatura inválida/adulterada; - ciphertext/nonce alterado; -
replay e mensagem duplicada; - persistência e recuperação de
histórico; - acesso ao histórico por não participante; - perda de chave
e restauração por backup.

Executar testes unitários, integração e, quando aplicável, carga. Testar
concorrência e condições de corrida no Go (`go test -race`).

## 12. Segurança e privacidade

-   TLS em todo tráfego; WSS externamente e mTLS entre serviços
    internos.
-   Validar identidade e autorização em cada operação.
-   Limitar tamanho e frequência de mensagens/conexões.
-   Rate limiting por conexão e identidade pseudônima; mecanismos contra
    spam/flood e denúncia/bloqueio.
-   Não registrar plaintext, chaves privadas, segredos ou tokens nos
    logs.
-   Minimizar IPs e metadados; documentar retenção e exclusão.
-   Mitigar XSS, CSRF quando aplicável, abuso de origem e ataques de
    negação de serviço.
-   Validar assinatura, autenticação GCM, IDs, sequência e replay.
-   Não tratar assinatura válida como prova de identidade civil.
-   Não afirmar anonimato absoluto.
-   Documentar modelo de ameaças e limitações de E2EE.

## 13. Observabilidade e operação

Evoluir para logs estruturados sem conteúdo sensível, métricas de
conexões/latência/erros/throughput e tracing distribuído. Tecnologias
candidatas: OpenTelemetry, Prometheus e Grafana. Implementar graceful
shutdown, health checks, timeouts e limites de recursos.

Em produção, não expor portas de PostgreSQL/Redis publicamente. Segredos
somente por variáveis/secret manager; `.env` real nunca vai para o Git.

## 14. Identidade visual

Tema escuro, tom discreto ("sussurro"). Usar sempre os tokens abaixo
como CSS custom properties; não introduzir cores fora da paleta sem
decisão explícita.

``` css
:root {
  /* Backgrounds */
  --color-background: #111019;
  --color-surface: #1B1926;
  --color-surface-secondary: #292638;

  /* Brand */
  --color-primary: #A78BFA;
  --color-primary-hover: #C4B5FD;

  /* Text */
  --color-text-primary: #EAE7F2;
  --color-text-secondary: #9691A5;

  /* Semantic */
  --color-success: #86C9A5;
  --color-warning: #E8B978;
  --color-error: #E58D98;

  /* Typography */
  --font-heading: "Sora", sans-serif;
  --font-body: "Inter", sans-serif;
}
```

Fontes servidas localmente (self-hosted, ex.: `next/font`), sem
requisições a CDNs externos em runtime, para compatibilidade com a CSP e
privacidade. Slogan: "Conversations without identity."

## 15. Regras de trabalho para o Claude Code

0.  **Confirmação obrigatória antes de criar ou modificar arquivos.**
    Antes de qualquer criação, edição, remoção ou renomeação de arquivo
    (código, testes, docs, configs, inclusive este CLAUDE.md), apresente a
    lista de arquivos afetados e um resumo do que será feito em cada um,
    e aguarde aprovação explícita do usuário. Leitura, busca e execução
    de testes/comandos que não alteram arquivos não precisam de
    confirmação. Uma aprovação vale apenas para o conjunto de mudanças
    apresentado; mudanças adicionais ou diferentes exigem nova
    confirmação.
1.  **Baby steps:** implemente uma mudança pequena por vez. Não avance
    para o próximo marco sem validar o atual.
2.  Antes de alterar código, inspecione a estrutura e os padrões
    existentes. Não presuma que o repositório ainda está vazio.
3.  Apresente brevemente o plano e os arquivos que pretende alterar
    antes de uma mudança abrangente.
4.  Não implemente funcionalidades futuras por antecipação.
5.  Preserve separação entre Handler, Service e Repository. Regras de
    negócio ficam no Service; SQL fica no Repository.
6.  **Não usar ORM.** Use SQL explícito, parametrizado e migrations
    versionadas.
7.  Para cada feature nova, adicionar no mínimo cinco cenários de testes
    de integração.
8.  Não inventar abstrações, interfaces, microsserviços ou dependências
    sem necessidade concreta.
9.  Não implementar criptografia própria. Usar Web Crypto
    API/bibliotecas consolidadas e documentar parâmetros e formatos.
10. Nunca enviar ou persistir chave privada no backend. Nunca persistir
    plaintext de mensagens.
11. Tratar erros, timeouts, cancellation, concorrência e idempotência.
12. Atualizar README e documentação/ADRs somente quando o comportamento
    ou uma decisão realmente mudar.
13. Não adicionar dependências sem explicar a necessidade.
14. Não alterar contratos `.proto` sem considerar compatibilidade e
    versionamento.
15. Ao concluir uma tarefa, informar: o que mudou, decisões tomadas,
    testes executados e próximos passos. Não declarar testes como
    executados se não foram.

## 16. Fora do escopo inicial

-   Cadastro por e-mail, telefone ou senha.
-   Perfis civis e verificação de identidade.
-   Grupos e chamadas de áudio/vídeo.
-   Kubernetes antes de existir necessidade operacional.
-   Microsserviços independentes antes de o monólito modular justificar
    a extração.
-   Criptografia implementada manualmente.
-   Chave mestra do servidor para recuperar mensagens.
