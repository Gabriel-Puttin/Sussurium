import type { SocketStatus } from "@/src/websocket/client";

import styles from "./ConnectionBanner.module.css";

interface Props {
  status: SocketStatus;
  onReconnect: () => void;
}

export function ConnectionBanner({ status, onReconnect }: Props) {
  if (status !== "closed") return null;
  return (
    <div className={styles.banner} role="alert">
      <span>Conexão com o servidor perdida.</span>
      <button type="button" className={styles.action} onClick={onReconnect}>
        Reconectar
      </button>
    </div>
  );
}
