"use client";

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";

import type { ChatState } from "@/src/chat/state";
import { MAX_TEXT_BYTES, textByteLength, type ErrorCode, type TextValidation } from "@/src/websocket/protocol";

import { ChatEndedCard } from "./ChatEndedCard";
import styles from "./ChatScreen.module.css";

interface Props {
  state: ChatState;
  onSend: (text: string) => TextValidation;
  onLeave: () => void;
  onBackHome: () => void;
  onDismissError: () => void;
}

const COUNTER_THRESHOLD = MAX_TEXT_BYTES - 500;

const ERROR_TEXT: Partial<Record<ErrorCode, string>> = {
  rate_limited: "Você está enviando rápido demais. Aguarde um instante.",
  message_too_long: "Mensagem longa demais.",
  empty_message: "A mensagem está vazia.",
  room_not_found: "Esta conversa já foi encerrada.",
};

const VALIDATION_TEXT: Record<Exclude<TextValidation, "ok">, string> = {
  empty: "Escreva algo antes de enviar.",
  too_long: `A mensagem passa do limite de ${MAX_TEXT_BYTES} bytes.`,
};

export function ChatScreen({ state, onSend, onLeave, onBackHome, onDismissError }: Props) {
  const [draft, setDraft] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);
  const endRef = useRef<HTMLLIElement>(null);
  const ended = state.screen === "ended";

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "end" });
  }, [state.messages.length, ended]);

  const bytes = textByteLength(draft);
  const serverError = state.error ? (ERROR_TEXT[state.error] ?? "Algo deu errado. Tente novamente.") : null;
  const errorText = localError ?? serverError;

  function submit(e?: FormEvent) {
    e?.preventDefault();
    const result = onSend(draft);
    if (result === "ok") {
      setDraft("");
      setLocalError(null);
    } else {
      setLocalError(VALIDATION_TEXT[result]);
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      submit();
    }
  }

  return (
    <main className={styles.chat}>
      <header className={styles.header}>
        <div className={styles.peer}>
          <span className={styles.peerName}>Anônimo</span>
          <span className={styles.peerDot} data-online={!ended} aria-hidden="true" />
          <span className="sr-only">{ended ? "offline" : "online"}</span>
        </div>
        {!ended && (
          <button type="button" className={styles.leave} onClick={onLeave}>
            Encerrar
          </button>
        )}
      </header>

      <ol className={styles.messages} aria-live="polite" aria-label="Mensagens">
        {state.messages.map((m) => (
          <li key={m.id} className={styles.row} data-author={m.author}>
            {m.author === "system" ? (
              <p className={styles.system}>{m.text}</p>
            ) : (
              <p className={styles.bubble} data-author={m.author} data-status={m.status}>
                {m.text}
                {m.status === "failed" && <span className={styles.failed}>não enviada</span>}
              </p>
            )}
          </li>
        ))}
        <li ref={endRef} aria-hidden="true" />
      </ol>

      {ended ? (
        <ChatEndedCard reason={state.endReason} onBackHome={onBackHome} />
      ) : (
        <form className={styles.composer} onSubmit={submit}>
          {errorText && (
            <p className={styles.error} role="alert">
              {errorText}
              <button
                type="button"
                className={styles.dismiss}
                aria-label="Fechar aviso"
                onClick={() => {
                  setLocalError(null);
                  onDismissError();
                }}
              >
                ×
              </button>
            </p>
          )}
          <div className={styles.inputRow}>
            <label htmlFor="composer" className="sr-only">
              Mensagem
            </label>
            <textarea
              id="composer"
              className={styles.input}
              rows={1}
              placeholder="Escreva uma mensagem"
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={onKeyDown}
              autoFocus
              autoComplete="off"
            />
            <button type="submit" className={styles.send} aria-label="Enviar" disabled={draft.trim() === ""}>
              <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
                <path d="M12 19V5M5 12l7-7 7 7" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </button>
          </div>
          {bytes > COUNTER_THRESHOLD && (
            <p className={styles.counter} data-over={bytes > MAX_TEXT_BYTES}>
              {bytes}/{MAX_TEXT_BYTES} bytes
            </p>
          )}
        </form>
      )}
    </main>
  );
}
