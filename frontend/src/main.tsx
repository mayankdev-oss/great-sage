import logo from "../../docs/assets/logo.svg";
import { Family, type ShowBridge } from "./Family";
import type { ReviewBridge } from "./Review";
import { Gallery } from "./Gallery";
import { queue, type PhotoBridge } from "./photos";
import { Archive, type ArchiveKind, type Snapshot } from "./Archive";
import { visibleError } from "./errors";
import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  ArrowRight,
  ChevronRight,
  Eye,
  EyeOff,
  FolderOpen,
  FolderPlus,
  KeyRound,
  LockKeyhole,
  ShieldCheck,
  Images,
  Import,
  Download,
  HardDrive,
  RotateCcw,
  X,
} from "lucide-react";
import { Landscape } from "./Landscape";
import "./style.css";

type Mode = "unlock" | "create" | "recover";
type Report = {
  Verified: number;
  Duplicates: number;
  Skipped: number;
  Failed: number;
};
interface Bridge extends PhotoBridge, ReviewBridge, ShowBridge {
  Choose(): Promise<string>;
  Backup(code: string): Promise<Snapshot>;
  Restore(code: string): Promise<Snapshot>;
  ShowRecovery(): Promise<void>;
  Open(
    mode: Mode,
    password: string,
    code: string,
  ): Promise<{ Photos: string; Session: string }>;
  Transfer(exporting: boolean): Promise<{ Photos: string; Report: Report }>;
  Lock(): Promise<void>;
  Activity(): Promise<void>;
}
declare global {
  interface Window {
    go: { main: { App: Bridge } };
    runtime: {
      WindowFullscreen(): void;
      WindowIsFullscreen(): Promise<boolean>;
      WindowUnfullscreen(): void;
      EventsOn: (name: string, callback: () => void) => () => void;
    };
  }
}
const api = () => window.go.main.App;
const titles = {
  unlock: "Open your vault",
  create: "Create a vault",
  recover: "Recover access",
};
const actions = {
  unlock: "Unlock vault",
  create: "Create vault",
  recover: "Set new passphrase",
};

function App() {
  const [seconds, play] = useState(0);
  const [mode, setMode] = useState<Mode>("unlock");
  const [folder, setFolder] = useState("");
  const [pass, setPass] = useState("");
  const [code, setCode] = useState("");
  const [shown, setShown] = useState(false);
  const [visible, setVisible] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [tools, setTools] = useState(false);
  const [session, setSession] = useState("");
  const [count, setCount] = useState<string>();
  const [confirm, setConfirm] = useState(false);
  const [report, setReport] = useState<{ data: Report; exported: boolean }>();
  const [archive, setArchive] = useState<ArchiveKind>();
  const [notice, setNotice] = useState("");
  const generation = useRef(0);
  function reset(next: Mode) {
    generation.current++;
    play(0);
    setArchive(undefined);
    setNotice("");
    setFolder("");
    setMode(next);
    setShown(false);
    setVisible(false);
    setPass("");
    setCode("");
    setError("");
    setBusy("");
    setTools(false);
    setSession("");
    setCount(undefined);
    setConfirm(false);
    setReport(undefined);
  }
  function lock() {
    reset("unlock");
    void api().Lock();
  }
  useEffect(() => {
    const off = window.runtime?.EventsOn("locked", () => reset("unlock"));
    let last = 0;
    function activity(e: Event) {
      if (e instanceof KeyboardEvent && e.key === "Escape") {
        lock();
        return;
      }
      if (Date.now() - last > 5000) {
        last = Date.now();
        void api().Activity();
      }
    }
    window.addEventListener("keydown", activity);
    window.addEventListener("pointerdown", activity);
    return () => {
      off?.();
      window.removeEventListener("keydown", activity);
      window.removeEventListener("pointerdown", activity);
    };
  }, []);
  async function run<T>(
    label: string,
    task: () => Promise<T>,
    apply: (result: T) => void,
  ) {
    const gen = generation.current;
    setNotice("");
    setBusy(label);
    setError("");
    try {
      const result = await task();
      if (gen === generation.current) apply(result);
    } catch (e) {
      if (gen === generation.current) setError(visibleError(e));
    } finally {
      if (gen === generation.current) setBusy("");
    }
  }
  function openArchive(kind?: ArchiveKind) {
    setNotice("");
    setError("");
    setCode("");
    setPass("");
    setVisible(false);
    setReport(undefined);
    setArchive(kind);
  }
  function submitArchive(secret: string) {
    const restoring = archive === "restore";
    void run(
      restoring ? "Restoring and verifying…" : "Copying and verifying…",
      () => (restoring ? api().Restore(secret) : api().Backup(secret)),
      (result) => {
        setArchive(undefined);
        if (restoring) setFolder(result.Folder);
        const photos =
          result.Photos + " " + (result.Photos === 1 ? "photo" : "photos");
        setNotice(
          restoring
            ? "Restored and verified " +
                photos +
                ". Unlock with the original passphrase."
            : "Verified " + photos + " in " + result.Folder + ".",
        );
      },
    );
  }
  function transfer(exporting: boolean) {
    setTools(true);
    const gen = generation.current;
    setConfirm(false);
    setReport(undefined);
    void run(
      exporting ? "Exporting originals…" : "Verifying photos…",
      () =>
        queue.run(() => {
          if (gen !== generation.current) throw new Error("cancelled");
          return api().Transfer(exporting);
        }, new AbortController().signal),
      (r) => {
        setCount(r.Photos);
        if (!exporting && r.Photos !== "0") setTools(false);
        setReport({ data: r.Report, exported: exporting });
      },
    );
  }
  const unlocked = count !== undefined && session !== "";
  const creating = mode === "create";
  const unlock = mode === "unlock";
  if (unlocked && seconds)
    return <Family session={session} seconds={seconds} lock={lock} />;
  if (unlocked && !tools && count !== "0") {
    const r = report?.data;
    return (
      <Gallery
        play={play}
        session={session}
        folder={folder}
        lock={lock}
        manage={() => {
          setTools(true);
          setReport(undefined);
        }}
        importFolder={() => transfer(false)}
        summary={
          r && !report.exported
            ? [
                r.Verified + " verified",
                r.Duplicates + " duplicates",
                r.Skipped + " skipped",
                r.Failed + " failed",
              ].join(" · ")
            : ""
        }
      />
    );
  }
  const ready = folder && pass && (unlock || (code && (!creating || shown)));
  return (
    <main>
      <aside>
        <Landscape />
        <div className="brand">
          <img className="mark" src={logo} alt="" />
          Family Vault
        </div>
        <div className="caption">
          A private home for
          <br />
          family photos.
        </div>
        <div className="local">
          <ShieldCheck size={17} />
          Stored on this PC
        </div>
      </aside>
      <section>
        <header>
          <span className="stage">Safety prototype</span>
          {unlocked ? (
            <button className="link" onClick={lock}>
              <LockKeyhole />
              Lock vault
            </button>
          ) : (
            <span className="status">
              <LockKeyhole />
              Locked
            </span>
          )}
        </header>
        <div className="panel">
          {archive ? (
            <Archive
              kind={archive}
              busy={busy}
              cancel={() => openArchive()}
              lock={lock}
              submit={submitArchive}
            />
          ) : !unlocked ? (
            <>
              <h1>{titles[mode]}</h1>
              <p>
                {unlock
                  ? "Choose your vault folder and enter your passphrase."
                  : creating
                    ? "Choose an empty local NTFS folder outside cloud sync. Use disposable photos only."
                    : "Enter your offline recovery key and choose a new passphrase. Older backups keep their credentials."}
              </p>
              <form
                autoComplete="off"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!ready || busy) return;
                  void run(
                    "Opening vault…",
                    () => api().Open(mode, pass, code),
                    (n) => {
                      setPass("");
                      setCode("");
                      setVisible(false);
                      setSession(n.Session);
                      setCount(n.Photos);
                    },
                  );
                }}
              >
                <fieldset disabled={!!busy}>
                  <label>Vault folder</label>
                  <button
                    type="button"
                    className="field picker"
                    onClick={() =>
                      run(
                        "Selecting folder…",
                        () => api().Choose(),
                        (f) => {
                          setFolder(f);
                          setCode("");
                          setShown(false);
                        },
                      )
                    }
                  >
                    <FolderOpen />
                    <span>{folder || "Choose folder"}</span>
                    <ChevronRight />
                  </button>
                  <label htmlFor="pass">
                    {unlock ? "Passphrase" : "New passphrase"}
                  </label>
                  <div className="field">
                    <input
                      id="pass"
                      autoComplete="new-password"
                      type={visible ? "text" : "password"}
                      spellCheck={false}
                      value={pass}
                      onChange={(e) => setPass(e.target.value)}
                      placeholder={
                        unlock ? "Enter passphrase" : "At least 15 characters"
                      }
                    />
                    <button
                      type="button"
                      aria-label={
                        visible ? "Hide passphrase" : "Show passphrase"
                      }
                      onClick={() => setVisible(!visible)}
                    >
                      {visible ? <EyeOff /> : <Eye />}
                    </button>
                  </div>
                  {!unlock && (
                    <>
                      <div className="line">
                        <label htmlFor="key">Recovery key</label>
                        {creating && (
                          <button
                            type="button"
                            className="link"
                            disabled={!folder}
                            onClick={() =>
                              run(
                                "Showing key…",
                                () => api().ShowRecovery(),
                                () => setShown(true),
                              )
                            }
                          >
                            <KeyRound />
                            {shown ? "Show again" : "Show key"}
                          </button>
                        )}
                      </div>
                      <div className="field">
                        <input
                          id="key"
                          autoComplete="off"
                          type="password"
                          disabled={creating && !shown}
                          value={code}
                          onChange={(e) =>
                            setCode(e.target.value.trim().toUpperCase())
                          }
                          placeholder={
                            creating
                              ? "Show, record and re-enter your key"
                              : "Enter recovery key"
                          }
                        />
                      </div>
                    </>
                  )}
                  <button className="primary" disabled={!ready} type="submit">
                    {busy || actions[mode]}
                    <ArrowRight />
                  </button>
                </fieldset>
              </form>
              {unlock ? (
                <>
                  {" "}
                  <div className="alternatives">
                    <button
                      disabled={!!busy}
                      className="link"
                      onClick={() => reset("recover")}
                    >
                      <KeyRound />
                      Use recovery key
                    </button>
                    <button
                      disabled={!!busy}
                      className="link"
                      onClick={() => reset("create")}
                    >
                      <FolderPlus />
                      Create a vault
                    </button>
                  </div>
                  <button
                    disabled={!!busy}
                    className="link back"
                    onClick={() => openArchive("restore")}
                  >
                    <RotateCcw />
                    Restore from backup
                  </button>
                </>
              ) : (
                <button
                  className="link back"
                  disabled={!!busy}
                  onClick={() => reset("unlock")}
                >
                  Back to unlock
                </button>
              )}
            </>
          ) : (
            <>
              <div className="eyebrow">
                <FolderOpen />
                {folder}
              </div>
              <h1>
                {count} {count === "1" ? "photo" : "photos"}
              </h1>
              <p>
                Import creates encrypted copies. Your originals stay visible in
                their source folders.
              </p>
              {count !== "0" && !confirm && !busy && (
                <button
                  className="link back"
                  onClick={() => {
                    setTools(false);
                    setError("");
                    setReport(undefined);
                  }}
                >
                  <Images />
                  Browse photos
                </button>
              )}
              {confirm ? (
                <div className="confirm">
                  <strong>Export all originals?</strong>
                  <p>
                    Anyone with access to the destination can read these photos.
                    Choose an empty, non-synced folder.
                  </p>
                  <button className="primary" onClick={() => transfer(true)}>
                    Choose destination <ArrowRight />
                  </button>
                  <button
                    className="link back"
                    onClick={() => setConfirm(false)}
                  >
                    Cancel
                  </button>
                </div>
              ) : (
                <>
                  <button
                    className="primary"
                    disabled={!!busy}
                    onClick={() => transfer(false)}
                  >
                    <Import />
                    Import a folder
                  </button>
                  <button
                    className="secondary"
                    disabled={!!busy}
                    onClick={() => openArchive("backup")}
                  >
                    <HardDrive />
                    Back up vault
                  </button>
                  <button
                    className="secondary"
                    disabled={!!busy || count === "0"}
                    onClick={() => setConfirm(true)}
                  >
                    <Download />
                    Export all originals
                  </button>
                </>
              )}
              {busy && (
                <div className="line progress" role="status">
                  {busy}
                  <button className="link" onClick={lock}>
                    <X />
                    Stop and lock
                  </button>
                </div>
              )}
              {report && (
                <p role="status" className="report">
                  {report.exported
                    ? `${report.data.Verified} originals exported`
                    : `${report.data.Verified} verified · ${report.data.Duplicates} duplicates · ${report.data.Skipped} skipped · ${report.data.Failed} failed`}
                </p>
              )}
              <p className="small">
                JPEG and PNG only. Keep a separate backup. Automatic lock after
                five idle minutes.
              </p>
            </>
          )}
          {notice && (
            <p role="status" className="report">
              {notice}
            </p>
          )}
          {error && <p role="alert">{error}</p>}
        </div>
        <footer>For testing with disposable copies only</footer>
      </section>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
