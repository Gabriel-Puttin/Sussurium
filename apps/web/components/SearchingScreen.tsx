import styles from "./SearchingScreen.module.css";

interface Props {
  onCancel: () => void;
}

export function SearchingScreen({ onCancel }: Props) {
  return (
    <main className={styles.searching}>
      <div className={styles.pulse} aria-hidden="true">
        <span />
        <span />
        <span />
      </div>
      <h1 className={styles.title} role="status">
        Procurando alguém para conversar…
      </h1>
      <p className={styles.hint}>Você será conectado assim que outra pessoa estiver disponível.</p>
      <button type="button" className="btn btn-ghost" onClick={onCancel}>
        Cancelar
      </button>
    </main>
  );
}
