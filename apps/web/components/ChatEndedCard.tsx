import type { EndReason } from "@/src/chat/state";

import styles from "./ChatEndedCard.module.css";

interface Props {
  reason: EndReason | null;
  onBackHome: () => void;
}

const REASON_TEXT: Record<EndReason, string> = {
  you_left: "Você encerrou a conversa.",
  partner_left: "O anônimo saiu da conversa.",
  partner_disconnected: "O anônimo desconectou.",
  connection_lost: "A conexão com o servidor caiu.",
};

export function ChatEndedCard({ reason, onBackHome }: Props) {
  return (
    <section className={styles.card} aria-labelledby="ended-title">
      <h2 id="ended-title" className={styles.title}>
        Conversa encerrada
      </h2>
      <p className={styles.reason}>{reason ? REASON_TEXT[reason] : "A conversa terminou."}</p>
      <button type="button" className="btn btn-primary" onClick={onBackHome} autoFocus>
        Voltar ao início
      </button>
    </section>
  );
}
