import styles from "./HomeScreen.module.css";

interface Props {
  connected: boolean;
  onFind: () => void;
}

export function HomeScreen({ connected, onFind }: Props) {
  return (
    <main className={styles.home}>
      <div className={styles.glow} aria-hidden="true" />
      <section className={styles.hero}>
        <p className={styles.brand}>Sussurium</p>
        <h1 className={styles.title}>
          Conversations
          <br />
          without identity.
        </h1>
        <p className={styles.lead}>
          Converse com alguém aleatório, em tempo real. Sem cadastro, sem e-mail, sem telefone.
        </p>
        <div className={styles.actions}>
          <button type="button" className="btn btn-primary" onClick={onFind} disabled={!connected}>
            Encontrar alguém
          </button>
          <span className={styles.status} data-connected={connected}>
            <span className={styles.dot} aria-hidden="true" />
            {connected ? "Conectado" : "Conectando ao servidor…"}
          </span>
        </div>
        <p className={styles.note}>
          Não pedimos dados pessoais, mas não prometemos anonimato absoluto: a infraestrutura ainda
          pode observar metadados como IP e horário das conexões.
        </p>
      </section>
    </main>
  );
}
