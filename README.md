# Sussurium

> **Conversations without identity.**

Sussurium é uma plataforma web de chat aleatório 1:1, em tempo real e
sem cadastro tradicional. Pessoas podem encontrar alguém para conversar,
trocar mensagens com criptografia ponta a ponta e recuperar o histórico
posteriormente --- sem e-mail, telefone ou perfil civil.

**Status:** planejamento / desenvolvimento inicial.

## Visão do projeto

O Sussurium busca explorar tecnologias de comunicação e segurança além
do CRUD tradicional:

-   WebSocket para comunicação bidirecional em tempo real.
-   gRPC sobre HTTP/2 para comunicação interna entre componentes
    backend.
-   Protocol Buffers para contratos de serviços.
-   Go para backend concorrente.
-   Criptografia ponta a ponta com chaves geradas no cliente.
-   Redis para matchmaking, presença e estado efêmero.
-   PostgreSQL para persistência de histórico cifrado.

### Princípios

1.  **Sem cadastro tradicional:** não solicitar e-mail, telefone ou
    senha.
2.  **Identidade pseudônima:** cada instalação possui uma identidade
    criptográfica persistente.
3.  **Privacidade por padrão:** o servidor armazena apenas mensagens
    cifradas.
4.  **Comunicação em tempo real:** matchmaking aleatório e chat 1:1.
5.  **Baby steps:** desenvolvimento incremental, com entregas pequenas e
    testáveis.

> Sem cadastro não significa anonimato absoluto. A infraestrutura pode
> observar metadados de conexão. O projeto busca minimizar a coleta e a
> retenção dessas informações.

## Como funcionará

1.  O usuário acessa a aplicação sem criar uma conta tradicional.
2.  O navegador gera ou recupera uma identidade criptográfica local.
3.  O usuário solicita encontrar alguém.
4.  O serviço de matchmaking associa dois participantes disponíveis.
5.  Uma sala privada é criada.
6.  Os clientes trocam e verificam informações públicas das identidades
    criptográficas.
7.  As mensagens são cifradas e assinadas no navegador antes de serem
    enviadas.
8.  O backend armazena e encaminha os envelopes cifrados.
9.  Os participantes autorizados recuperam e descriptografam o histórico
    com suas chaves privadas.

## Arquitetura planejada

``` mermaid
flowchart TB
    subgraph CLIENT["Client"]
        WEB["Next.js + TypeScript"]
        CRYPTO["Web Crypto API"]
        IDB["IndexedDB"]
        WEB <--> CRYPTO
        CRYPTO <--> IDB
    end

    GW["Go Realtime Gateway<br/>WebSocket + TLS"]

    subgraph BACKEND["Modular Go Backend"]
        MATCH["Matchmaking"]
        ROOM["Room"]
        MSG["Messaging"]
        ID["Identity"]
    end

    REDIS[("Redis<br/>Queue / Presence / Pub/Sub")]
    PG[("PostgreSQL<br/>Encrypted History / Metadata")]

    WEB <-->|HTTPS / WSS| GW
    GW <-->|gRPC / HTTP2| BACKEND
    MATCH <--> REDIS
    ROOM <--> REDIS
    ROOM <--> PG
    MSG <--> PG
    MSG <--> REDIS
    ID <--> PG
```

A arquitetura começa como um **monólito modular**, com limites claros
entre responsabilidades. A extração de serviços independentes será
considerada quando houver necessidade concreta.

### Componentes

  Componente            Responsabilidade
  --------------------- -------------------------------------------------------
  Next.js               Interface e experiência do usuário
  Web Crypto API        Criptografia e assinaturas no cliente
  IndexedDB             Armazenamento local de chaves
  Go Realtime Gateway   Conexões WebSocket e roteamento
  Matchmaking           Fila e pareamento aleatório
  Room                  Salas, participantes e autorização
  Messaging             Validação, persistência e entrega de envelopes
  Identity              Registro e gerenciamento de chaves públicas
  Redis                 Estado temporário, presença e distribuição de eventos
  PostgreSQL            Identidades pseudônimas, salas e histórico cifrado

## Stack tecnológica

  Camada                      Tecnologia
  --------------------------- -------------------------
  Backend                     Go
  Frontend                    Next.js + TypeScript
  Comunicação externa         WebSocket + TLS
  Comunicação interna         gRPC + HTTP/2
  Contratos                   Protocol Buffers
  Criptografia no cliente     Web Crypto API
  Criptografia de mensagens   AES-256-GCM
  Encapsulamento de chaves    RSA-2048 OAEP + SHA-256
  Assinaturas digitais        RSA-2048 PSS + SHA-256
  Estado temporário           Redis
  Banco de dados              PostgreSQL
  Ambiente local              Docker Compose

## Segurança e criptografia

A criptografia é realizada no cliente. O servidor não deve receber
chaves privadas nem conteúdo de mensagens em texto puro.

### Estratégia criptográfica

-   **AES-256-GCM:** criptografa o conteúdo de cada mensagem com uma
    chave aleatória e nonce exclusivo.
-   **RSA-2048 OAEP / SHA-256:** protege a chave AES para cada
    participante autorizado.
-   **RSA-2048 PSS / SHA-256:** assina o envelope da mensagem.
-   **SHA-256:** utilizado em fingerprints e operações de hash.

Cada participante possui pares de chaves distintos para criptografia e
assinatura. A chave AES de cada mensagem é encapsulada para remetente e
destinatário, permitindo que ambos recuperem o histórico.

As chaves privadas permanecem no dispositivo. Um mecanismo futuro de
backup criptografado permitirá recuperar a identidade em outro
dispositivo. Sem a chave privada ou seu backup, o histórico cifrado não
poderá ser recuperado.

### Limitações conhecidas

-   RSA-2048, nesse desenho, não fornece forward secrecy.
-   Assinatura válida comprova posse da chave privada correspondente,
    não identidade civil.
-   A troca inicial de chaves precisa de proteção contra substituição;
    fingerprints poderão ser comparados por canal externo.
-   E2EE não protege contra XSS, comprometimento do dispositivo ou
    frontend adulterado entregue ao navegador.
-   A aplicação não promete anonimato absoluto; metadados de rede podem
    existir.

## Persistência

O PostgreSQL armazenará: - Identidades pseudônimas. - Chaves públicas,
fingerprints e versões. - Salas e participantes. - Mensagens cifradas,
nonces e assinaturas. - Chaves AES encapsuladas para os participantes
autorizados.

O Redis armazenará: - Fila de matchmaking. - Presença e estado online. -
Estado temporário das salas. - Informações de conexão e eventos entre
instâncias.

O histórico será persistente e cifrado. O backend não terá uma chave
mestra para descriptografar conversas.

## Roadmap

O desenvolvimento será incremental. Cada etapa deve funcionar e ser
testada antes de iniciar a próxima.

  -----------------------------------------------------------------------
  Marco                               Entrega
  ----------------------------------- -----------------------------------
  1\. Fundação                        Go, Next.js, WebSocket e chat em
                                      memória

  2\. Matchmaking                     Redis, pareamento aleatório, salas
                                      e presença

  3\. Identidade                      Geração RSA, registro de chaves e
                                      fingerprints

  4\. E2EE                            AES-GCM, RSA-OAEP, RSA-PSS e
                                      validação

  5\. Persistência                    PostgreSQL, histórico cifrado e
                                      backup de chaves

  6\. gRPC                            Contratos `.proto`, serviços e
                                      streaming

  7\. Escala e produção               Múltiplas instâncias,
                                      observabilidade e testes de carga
  -----------------------------------------------------------------------

### Primeiro milestone

O primeiro objetivo é conectar dois navegadores ao backend Go,
associá-los aleatoriamente e permitir troca de mensagens em tempo real.

**Escopo inicial:** Go + WebSocket + Next.js + matchmaking em memória.

PostgreSQL, Redis, gRPC e criptografia serão introduzidos em etapas
posteriores, evitando complexidade prematura.

## Estrutura planejada

``` text
sussurium/
├── apps/
│   └── web/
├── backend/
│   ├── cmd/
│   ├── internal/
│   │   ├── gateway/
│   │   ├── matchmaking/
│   │   ├── room/
│   │   ├── messaging/
│   │   ├── identity/
│   │   └── infrastructure/
│   ├── migrations/
│   └── tests/
├── proto/
├── deployments/
├── docs/
│   ├── architecture/
│   ├── security/
│   └── decisions/
├── scripts/
├── .env.example
├── Makefile
└── README.md
```

A estrutura será criada conforme cada componente for implementado; não é
necessário criar diretórios vazios antecipadamente.

## Qualidade e testes

Cada nova feature deverá incluir pelo menos cinco cenários de testes de
integração relevantes.

Cenários importantes: - Pareamento simultâneo sem associação
duplicada. - Cancelamento e desconexão durante o matchmaking. -
Reconexão e recuperação de estado. - Bloqueio de acesso ao histórico por
não participante. - Rejeição de assinatura inválida ou adulterada. -
Falha de autenticação GCM após alteração do ciphertext. - Rejeição de
mensagens duplicadas ou replay. - Recuperação do histórico com as chaves
corretas. - Impossibilidade de descriptografar sem a chave privada. -
Detecção de alteração de chave pública.

## Documentação

-   `CLAUDE.md`: contexto, decisões arquiteturais e instruções para o
    Claude Code.
-   `docs/architecture/`: diagramas e documentação de arquitetura.
-   `docs/security/`: modelo de ameaças e decisões criptográficas.
-   `docs/decisions/`: Architecture Decision Records (ADRs).

## Status

Projeto em fase de planejamento e início de implementação.
Funcionalidades, contratos e estrutura descritos neste README
representam a arquitetura pretendida e podem evoluir conforme os marcos
forem concluídos.
