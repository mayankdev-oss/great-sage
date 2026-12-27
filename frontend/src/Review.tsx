import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  Monitor,
  ChevronDown,
  ChevronUp,
  ChevronLeft,
  ChevronRight,
  Trash2,
  GalleryHorizontalEnd,
  LockKeyhole,
  CalendarDays,
  Plus,
  Check,
} from "lucide-react";
import { PhotoImage } from "./PhotoImage";
import { queue, describeDay, type Photo } from "./photos";
import { visibleError } from "./errors";
import "./review.css";

type Action =
  | "list"
  | "add"
  | "remove"
  | "earlier"
  | "later"
  | "sort"
  | "clear";
export interface ReviewBridge {
  Review(session: string, action: Action, id: string): Promise<Photo[]>;
}

export function useReview(session: string) {
  const [items, setItems] = useState<Photo[]>([]);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");
  const lifetime = useRef(new AbortController());
  async function edit(action: Action, id = "") {
    const signal = lifetime.current.signal;
    setBusy(true);
    setError("");
    try {
      const list = await queue.run(
        () => window.go.main.App.Review(session, action, id),
        signal,
        true,
      );
      if (!signal.aborted) setItems(list);
    } catch (e) {
      if (!signal.aborted)
        setError(visibleError(e) || "Unable to update slideshow");
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  }
  useEffect(() => {
    void edit("list");
    return () => lifetime.current.abort();
  }, [session]);
  return { items, busy, error, edit };
}
export type ReviewState = ReturnType<typeof useReview>;

export function AddSlide({
  review,
  id,
  ready,
}: {
  review: ReviewState;
  id: string;
  ready: boolean;
}) {
  const added = review.items.some((p) => p.ID === id);
  return (
    <>
      <button
        className="add-slide"
        aria-pressed={added}
        disabled={!ready || review.busy}
        onClick={() => review.edit(added ? "remove" : "add", id)}
        title={
          added
            ? "Remove from slideshow"
            : "Add this full photo to your slideshow"
        }
      >
        {added ? <Check /> : <Plus />}
        {added ? "In slideshow" : "Add to slideshow"}
      </button>
      {review.error && <span role="alert">{review.error}</span>}
    </>
  );
}

type Props = {
  play: (seconds: number) => void;
  session: string;
  review: ReviewState;
  close: () => void;
  lock: () => void;
};
export function Review({ session, review, close, lock, play }: Props) {
  const [seconds, setSeconds] = useState(5);
  const dialog = useRef<HTMLDialogElement>(null);
  const current = useRef<HTMLButtonElement>(null);
  const { items, busy, error, edit } = review;
  const [selected, setSelected] = useState("");
  const index = Math.max(
    0,
    items.findIndex((p) => p.ID === selected),
  );
  const photo = items[index];
  useLayoutEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  useLayoutEffect(() => {
    current.current?.scrollIntoView({ block: "nearest" });
  }, [photo?.ID, index]);
  function move(delta: number) {
    if (items[index + delta]) setSelected(items[index + delta].ID);
  }
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopImmediatePropagation();
        close();
      }
      if (e.target instanceof HTMLSelectElement) return;
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        e.preventDefault();
        move(e.key === "ArrowLeft" ? -1 : 1);
      }
    }
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  });
  return (
    <dialog
      className="review"
      ref={dialog}
      aria-label="Private slideshow review"
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
    >
      <div className="review-head">
        <button onClick={close}>
          <ArrowLeft />
          Back to photos
        </button>
        <strong>Private review</strong>
        <button onClick={lock}>
          <LockKeyhole />
          Lock vault
        </button>
      </div>
      {!photo ? (
        <div className="review-empty">
          <GalleryHorizontalEnd />
          <h1>Choose your photos</h1>
          <p>
            Open a photo and choose <b>Add to slideshow</b>. Only photos you add
            will play. You can also choose from date filters and person
            searches.
          </p>
          <button className="gallery-btn solid" onClick={close}>
            Browse photos
          </button>
        </div>
      ) : (
        <div className="review-layout">
          <div className="review-preview">
            <div className="review-frame">
              <PhotoImage key={photo.ID} photo={photo} full session={session} />
            </div>
            <div className="review-caption">
              <button
                aria-label="Previous selection"
                disabled={!index}
                onClick={() => move(-1)}
              >
                <ChevronLeft />
              </button>
              <span>
                {index + 1} of {items.length}
              </span>
              <button
                aria-label="Next selection"
                disabled={index + 1 === items.length}
                onClick={() => move(1)}
              >
                <ChevronRight />
              </button>
            </div>
          </div>
          <div className="review-panel">
            <div className="review-title">
              <h1>Slideshow</h1>
              <span>{items.length}</span>
            </div>
            <div className="order-line">
              <button disabled={busy} onClick={() => edit("sort")}>
                <CalendarDays />
                Capture order
              </button>
              <button disabled={busy} onClick={() => edit("clear")}>
                Clear all
              </button>
            </div>
            <div className="review-list">
              {items.map((p, i) => (
                <button
                  ref={index === i ? current : null}
                  key={p.ID}
                  aria-pressed={index === i}
                  onClick={() => setSelected(p.ID)}
                >
                  <span>{i + 1}</span>
                  <PhotoImage session={session} photo={p} />
                  <span className="review-label">
                    <b>{p.Name}</b>
                    <small>{describeDay(p.Day)}</small>
                  </span>
                </button>
              ))}
            </div>
            <div className="review-edit">
              <button
                disabled={busy || index === 0}
                onClick={() => {
                  setSelected(photo.ID);
                  void edit("earlier", photo.ID);
                }}
              >
                <ChevronUp />
                Earlier
              </button>
              <button
                disabled={busy || index + 1 === items.length}
                onClick={() => {
                  setSelected(photo.ID);
                  void edit("later", photo.ID);
                }}
              >
                <ChevronDown />
                Later
              </button>
              <button
                disabled={busy}
                onClick={() => {
                  setSelected((items[index + 1] || items[index - 1])?.ID ?? "");
                  void edit("remove", photo.ID);
                }}
              >
                <Trash2 />
                Remove
              </button>
            </div>
            <label className="timing">
              Time per photo
              <select
                value={seconds}
                onChange={(e) => setSeconds(Number(e.target.value))}
              >
                {Array.from({ length: 29 }, (_, i) => (
                  <option key={i} value={i + 2}>
                    {i + 2} seconds
                  </option>
                ))}
              </select>
            </label>
            <button
              className="gallery-btn solid setup"
              disabled={busy || !items.length || !!error}
              onClick={() => play(seconds)}
            >
              <Monitor />
              Set up playback
            </button>
            <p className="hint">
              The library will close before you confirm the screen. Playback
              ends by locking the vault.
            </p>
            {error && <p role="alert">{error}</p>}
          </div>
        </div>
      )}
    </dialog>
  );
}
