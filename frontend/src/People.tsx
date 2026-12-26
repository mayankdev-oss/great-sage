import { useEffect, useRef, useState } from "react";
import { FolderOpen, Images, Pause, Play, ScanFace, X } from "lucide-react";
import {
  queue,
  imageURL,
  type FaceProgress,
  type Reference,
  type IndexAction,
  type Box,
} from "./photos";
import { visibleError } from "./errors";
import "./people.css";

export function boxStyle(b: Box) {
  return {
    left: b.X * 100 + "%",
    top: b.Y * 100 + "%",
    width: b.W * 100 + "%",
    height: b.H * 100 + "%",
  };
}

type Props = {
  session: string;
  selected: string;
  change: (id: string) => void;
  picking: boolean;
  pick: (yes: boolean) => void;
  picked?: { id: string };
  close: () => void;
};

function ReferencePicture({
  reference,
  choose,
  selected,
}: {
  reference: Reference;
  choose: (id: string) => void;
  selected: string;
}) {
  const [url, setUrl] = useState("");
  useEffect(() => {
    const src = imageURL(reference.Image);
    setUrl(src);
    return () => URL.revokeObjectURL(src);
  }, [reference]);
  return (
    <div className="reference-image">
      {url && <img src={url} alt="Reference photo" draggable={false} />}
      {reference.Choices.map((c, i) => (
        <button
          key={c.Handle}
          className="choice"
          aria-label={"Select face " + (i + 1)}
          aria-pressed={c.Handle === selected}
          style={boxStyle(c.Box)}
          onClick={() => choose(c.Handle)}
        >
          <span>{i + 1}</span>
        </button>
      ))}
    </div>
  );
}

export function People({
  session,
  selected,
  change,
  picking,
  pick,
  picked,
  close,
}: Props) {
  const [state, setState] = useState<FaceProgress>();
  const [running, setRunning] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [ref, setRef] = useState<Reference>();
  const lifetime = useRef(new AbortController());
  const api = window.go.main.App;
  const signal = lifetime.current.signal;

  async function command(action: IndexAction) {
    setBusy(action);
    setError("");
    try {
      const result = await queue.run(
        () => api.FaceIndex(session, action),
        signal,
        true,
      );
      if (signal.aborted) return;
      setState(result);
      if (action === "disable") {
        setConfirm(false);
        reset();
      }
      if (action === "enable" || action === "retry")
        setRunning(result.Done < result.Total);
    } catch (e) {
      if (!signal.aborted) setError(visibleError(e));
    } finally {
      if (!signal.aborted) setBusy("");
    }
  }
  useEffect(() => {
    void command("status");
    return () => {
      lifetime.current.abort();
      void queue
        .run(
          () => api.ClearReference(session),
          new AbortController().signal,
          true,
        )
        .catch(() => {});
    };
  }, [session]);

  // No timer or unbounded worker queue. Submit one item only after the
  // previous checkpoint, without turning passive processing into activity.
  useEffect(() => {
    if (!running) return;
    const job = new AbortController();
    async function index() {
      try {
        while (!job.signal.aborted) {
          const progress = await queue.run(
            () => api.FaceIndex(session, "next"),
            job.signal,
          );
          if (job.signal.aborted) return;
          setState(progress);
          if (progress.Done >= progress.Total) {
            setRunning(false);
            break;
          }
        }
      } catch (e) {
        if (!job.signal.aborted) {
          setError(visibleError(e));
          setRunning(false);
        }
      }
    }
    void index();
    return () => {
      job.abort();
      // A native step already in flight can commit after Pause. The queue
      // serializes this status read behind it, before any resumed step.
      if (!signal.aborted)
        void queue
          .run(() => api.FaceIndex(session, "status"), signal, true)
          .then(setState)
          .catch(() => {});
    };
  }, [running, session]);

  function reset() {
    setRef(undefined);
    change("");
    pick(false);
  }
  function clear() {
    reset();
    setError("");
    void queue
      .run(() => api.ClearReference(session), signal, true)
      .catch(() => {});
  }
  async function reference(id: string) {
    setRunning(false);
    reset();
    setBusy("reference");
    setError("");
    try {
      const result = await queue.run(
        () => api.ChooseReference(session, id),
        signal,
        true,
      );
      if (signal.aborted) return;
      setRef(result);
      if (result.Choices.length === 1) change(result.Choices[0].Handle);
    } catch (e) {
      if (!signal.aborted) setError(visibleError(e));
    } finally {
      if (!signal.aborted) setBusy("");
    }
  }
  useEffect(() => {
    if (picked) void reference(picked.id);
  }, [picked]);

  return (
    <div className="people" aria-label="Person search">
      <div className="people-head">
        <ScanFace />
        <strong>Find a person</strong>
        <span className="experiment">Experimental</span>
        <button
          aria-label="Close person search"
          disabled={busy === "disable"}
          onClick={close}
        >
          <X />
        </button>
      </div>
      {!state ? (
        <p role="status">{busy ? "Checking index…" : "Index unavailable"}</p>
      ) : !state.Enabled ? (
        <div className="consent">
          <p>
            Indexing processes faces in every vault photo, including bystanders.
            Face data is stored in your encrypted vault and is included in
            encrypted backups. Turning it off removes the active index. Older
            backups keep their copies.
          </p>
          <button
            disabled={!!busy}
            className="gallery-btn solid"
            onClick={() => command("enable")}
          >
            {busy ? "Checking models…" : "Enable and index"}
          </button>
        </div>
      ) : confirm ? (
        <div className="remove-index">
          <p>
            Remove the active face index and clear this search? Your photos stay
            in the vault. Existing backups can still contain face data.
          </p>
          <div className="people-actions">
            <button
              className="gallery-btn solid"
              disabled={!!busy}
              onClick={() => command("disable")}
            >
              Turn off and remove index
            </button>
            <button
              className="link"
              disabled={!!busy}
              onClick={() => setConfirm(false)}
            >
              Cancel
            </button>
          </div>
        </div>
      ) : (
        <>
          <div className="index-line">
            <progress value={state.Done} max={state.Total || 1} />
            <span>
              {state.Done} of {state.Total} processed
            </span>
            {state.Done < state.Total && !ref && !picking && (
              <button
                className="link"
                disabled={!!busy}
                onClick={() => {
                  setError("");
                  setRunning(!running);
                }}
              >
                {running ? (
                  <>
                    <Pause />
                    Pause
                  </>
                ) : (
                  <>
                    <Play />
                    Resume
                  </>
                )}
              </button>
            )}
            {state.Failed > 0 && !running && !ref && (
              <button
                className="link"
                disabled={!!busy}
                onClick={() => command("retry")}
              >
                Retry failed
              </button>
            )}
            <button
              className="link off"
              disabled={!!busy}
              onClick={() => {
                setRunning(false);
                setConfirm(true);
              }}
            >
              Turn off
            </button>
          </div>
          <p className="coverage">
            {state.Done < state.Total ? "Partial coverage. " : ""}
            {state.NoFaces} without faces · {state.LowQuality} low quality ·{" "}
            {state.Failed} failed
          </p>
          {ref ? (
            <div className="person-reference">
              <ReferencePicture
                reference={ref}
                selected={selected}
                choose={change}
              />
              <div>
                <strong>
                  {selected ? "Likely matches" : "Select a face in the photo"}
                </strong>
                <p>
                  {selected
                    ? "Results are ranked by similarity and can include the wrong person. Exact copies of the reference are excluded."
                    : "Choose a numbered box to search for that person."}
                </p>
                <button className="link" onClick={clear}>
                  Change reference
                </button>
              </div>
            </div>
          ) : picking ? (
            <div className="people-actions">
              <strong>Choose a reference photo in the grid below.</strong>
              <button className="link" onClick={() => pick(false)}>
                Cancel
              </button>
            </div>
          ) : (
            <div className="people-actions">
              <button
                className="gallery-btn"
                disabled={!!busy}
                onClick={() => reference("")}
              >
                <FolderOpen />
                Choose local photo
              </button>
              <button
                className="gallery-btn"
                disabled={!!busy}
                onClick={() => {
                  setRunning(false);
                  setError("");
                  pick(true);
                }}
              >
                <Images />
                Use vault photo
              </button>
              <small>
                {busy === "reference"
                  ? "Looking for faces…"
                  : "The search reference stays in memory."}
              </small>
            </div>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </div>
  );
}
