# Protocolo WebSocket — v1 (marco 1)

Endpoint: `GET /ws` (em produção, `wss://`). Health check: `GET /healthz`.

## Envelope

```json
{ "event": "message.send", "version": 1, "request_id": "uuid", "payload": {} }
```

- `version` deve ser `1`; outro valor → erro `unsupported_version`.
- `request_id` é opcional (máx. 64 caracteres) e é ecoado na resposta
  direta e em erros. Eventos assíncronos (ex.: `matchmaking.found`) não
  têm `request_id`.
- Campos desconhecidos no envelope ou no payload são rejeitados. O
  cliente nunca informa o próprio ID: a sessão é sempre a da conexão.
- Somente frames de texto. Frame maior que 16 KiB fecha a conexão com
  `1009 (message too big)`.
- Rate limit por conexão: rajada de 20 eventos, recarga de 5/s. Excesso →
  erro `rate_limited` (o evento é descartado).

## Sessão

Ao conectar, o servidor envia `session.ready { session_id }`. O ID é
efêmero e gerado pelo servidor; reconectar cria uma nova sessão e a sala
anterior é encerrada (`partner_disconnected` para o parceiro). Será
substituído pela identidade pseudônima no marco 3.

## Eventos cliente → servidor

| Evento               | Payload                 | Resposta                                       |
|----------------------|-------------------------|------------------------------------------------|
| `matchmaking.find`   | —                       | `matchmaking.queued` ou `matchmaking.found`    |
| `matchmaking.cancel` | —                       | `matchmaking.cancelled { was_queued }` (idempotente) |
| `room.leave`         | `{ room_id }`           | `room.closed` para ambos                       |
| `message.send`       | `{ room_id, text }`     | `message.sent` (remetente), `message.received` (parceiro) |
| `connection.ping`    | —                       | `connection.pong { server_time }`              |

## Eventos servidor → cliente

| Evento                  | Payload                                        |
|-------------------------|------------------------------------------------|
| `session.ready`         | `{ session_id }`                               |
| `matchmaking.queued`    | `{}`                                           |
| `matchmaking.cancelled` | `{ was_queued }`                               |
| `matchmaking.found`     | `{ room_id }`                                  |
| `room.closed`           | `{ room_id, reason }` — `you_left`, `partner_left`, `partner_disconnected` |
| `message.sent`          | `{ room_id, message_id, sent_at }`             |
| `message.received`      | `{ room_id, message_id, text, sent_at }`       |
| `connection.pong`       | `{ server_time }`                              |
| `error`                 | `{ code, message }`                            |

Códigos de erro: `invalid_envelope`, `unsupported_version`,
`unknown_event`, `invalid_payload`, `rate_limited`, `already_in_queue`,
`already_in_room`, `room_not_found`, `not_participant`, `empty_message`,
`message_too_long`, `internal_error`.

## Garantias de ordenação

- `matchmaking.queued` chega antes de `matchmaking.found`.
- `matchmaking.found` chega antes de `room.closed` da mesma sala.
- Um `message.received` pode, em corrida rara, chegar depois de
  `room.closed`; o cliente deve descartar eventos de salas que não estão
  ativas.

## Limites

- Texto: até 4096 bytes UTF-8, não vazio (apenas espaços conta como
  vazio).
- Heartbeat: ping de protocolo WebSocket a cada 30 s; sem pong em 10 s a
  conexão é encerrada.
- Cliente lento (fila de saída cheia) é desconectado com `1008`.
- Encerramento do servidor fecha conexões com `1001 (going away)`.

## Fora deste marco

Persistência, criptografia, identidade, `typing.update`,
`presence.update` e retomada de sessão após reconexão.
