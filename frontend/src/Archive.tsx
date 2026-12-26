import { useState } from "react";
import { ArrowRight, HardDrive, RotateCcw, X } from "lucide-react";

export type ArchiveKind = "backup" | "restore";
export type Snapshot = { Folder: string; Photos: number };

type Props = {
  kind: ArchiveKind;
  busy: string;
  submit: (key: string) => void;
  cancel: () => void;
  lock: () => void;
};

export function Archive({ kind, busy, submit, cancel, lock }: Props) {
  const [key, setKey] = useState("");
  const restore = kind === "restore";
  return (
    <>
      <div className="eyebrow">
        {restore ? <RotateCcw /> : <HardDrive />}Encrypted snapshot
      </div>
      <h1>{restore ? "Restore a vault" : "Back up your vault"}</h1>
      <p>
        {restore
          ? "Select a completed backup, then an empty local NTFS folder. Each photo will be verified before you can unlock the restored vault."
          : "Choose a folder on a separate physical disk. A new encrypted copy will be checked with your recovery key. Earlier backups stay unchanged."}
      </p>
      <form
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault();
          if (!key || busy) return;
          submit(key);
          setKey("");
        }}
      >
        <fieldset disabled={!!busy}>
          <label htmlFor="archive-key">Offline recovery key</label>
          <div className="field">
            <input
              type="password"
              id="archive-key"
              spellCheck={false}
              autoComplete="off"
              placeholder="Enter your recovery key"
              value={key}
              onChange={(e) => setKey(e.target.value.trim().toUpperCase())}
            />
          </div>
          <button type="submit" className="primary" disabled={!key}>
            {busy || (restore ? "Choose snapshot" : "Choose backup folder")}
            <ArrowRight />
          </button>
        </fieldset>
      </form>
      <p className="small">
        {restore
          ? "Use the passphrase from the time of the backup or reset it with the recovery key."
          : "Use a local NTFS drive outside cloud sync. Keep it connected until verification finishes."}
      </p>
      {busy ? (
        <button className="link back" onClick={lock}>
          <X />
          Stop and lock
        </button>
      ) : (
        <button className="link back" onClick={cancel}>
          Cancel
        </button>
      )}
    </>
  );
}
