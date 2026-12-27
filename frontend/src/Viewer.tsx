import { AddSlide, type ReviewState } from "./Review";
import { boxStyle } from "./People";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  LockKeyhole,
  Maximize,
  Minus,
  Plus,
} from "lucide-react";
import { PhotoImage } from "./PhotoImage";
import {
  queue,
  describeDay,
  type PhotoPage,
  type DateFilter,
  type Photo,
} from "./photos";
import "./viewer.css";

type Props = {
  review: ReviewState;
  session: string;
  initial: PhotoPage;
  index: number;
  cursors: string[];
  filter: DateFilter;
  close: () => void;
  lock: () => void;
};
type Point = { x: number; y: number };
const center = { x: 0, y: 0 };

function Frame({
  photo,
  session,
  review,
}: {
  photo: Photo;
  session: string;
  review: ReviewState;
}) {
  const [showMatch, setShowMatch] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  const drag = useRef<Point | null>(null);
  const [bounds, setBounds] = useState(center);
  const [size, setSize] = useState(center);
  const [offset, setOffset] = useState(center);
  const [zoom, setZoom] = useState(0);
  const ready = !!(size.x && size.y && bounds.x && bounds.y);
  const fit = ready ? Math.min(1, bounds.x / size.x, bounds.y / size.y) : 1;
  const scale = Math.max(fit, zoom);
  function clip(value: number, limit: number) {
    return Math.max(-limit, Math.min(limit, value));
  }
  const x = clip(offset.x, Math.max(0, (size.x * scale - bounds.x) / 2));
  const y = clip(offset.y, Math.max(0, (size.y * scale - bounds.y) / 2));
  const canPan = scale > fit;
  function change(target: number) {
    const next = Math.max(fit, Math.min(8, target));
    setZoom(next === fit ? 0 : next);
    setOffset(
      next === fit ? center : { x: (x * next) / scale, y: (y * next) / scale },
    );
  }
  useLayoutEffect(() => {
    const element = stage.current!;
    const resize = () =>
      setBounds({ x: element.clientWidth, y: element.clientHeight });
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (e.ctrlKey || e.metaKey || !ready) return;
      if (e.key === "+" || e.key === "=") change(scale * 1.4);
      else if (e.key === "-") change(scale / 1.4);
      else if (e.key === "0") change(0);
      else return;
      e.preventDefault();
    }
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  });
  return (
    <>
      <div
        className={"frame" + (canPan ? " movable" : "")}
        ref={stage}
        onDoubleClick={() => ready && change(canPan ? 0 : fit < 1 ? 1 : 2)}
        onWheel={(e) => {
          if (ready && e.deltaY) change(scale * (e.deltaY < 0 ? 1.2 : 1 / 1.2));
        }}
        onPointerDown={(e) => {
          if (!canPan) return;
          drag.current = { x: e.clientX - x, y: e.clientY - y };
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          if (drag.current)
            setOffset({
              x: e.clientX - drag.current.x,
              y: e.clientY - drag.current.y,
            });
        }}
        onLostPointerCapture={() => {
          drag.current = null;
        }}
      >
        <div
          className="frame-photo"
          style={
            ready
              ? {
                  width: size.x * scale,
                  height: size.y * scale,
                  transform: "translate(" + x + "px," + y + "px)",
                }
              : {}
          }
        >
          <PhotoImage
            session={session}
            photo={photo}
            full
            onSize={(w, h) => setSize({ x: w, y: h })}
          />
          {photo.Match && showMatch && ready && (
            <span className="match-outline" style={boxStyle(photo.Match)} />
          )}
        </div>
      </div>
      <div className="viewer-bottom">
        <div className="view-details">
          <strong title={photo.Name}>{photo.Name}</strong>
          <span>
            {describeDay(photo.Day)}
            {ready && "  ·  " + size.x + " × " + size.y}
          </span>
        </div>
        <div className="zoom">
          <button
            title="Zoom out (-)"
            aria-label="Zoom out"
            disabled={!canPan}
            onClick={() => change(scale / 1.4)}
          >
            <Minus />
          </button>
          <button
            title="Actual pixels"
            disabled={!ready}
            aria-label="Actual size"
            onClick={() => change(1)}
          >
            {ready ? Math.max(1, Math.round(scale * 100)) + "%" : "—"}
          </button>
          <button
            title="Zoom in (+)"
            aria-label="Zoom in"
            disabled={!ready || scale >= 8}
            onClick={() => change(scale * 1.4)}
          >
            <Plus />
          </button>
          <button
            title="Fit to window (0)"
            aria-label="Fit to window"
            disabled={!ready}
            onClick={() => change(0)}
          >
            <Maximize />
            Fit
          </button>
        </div>
        <div className="review-tools">
          <AddSlide id={photo.ID} review={review} ready={ready} />
          {photo.Match && (
            <button
              className="match-toggle"
              aria-pressed={showMatch}
              onClick={() => setShowMatch(!showMatch)}
            >
              {showMatch ? "Hide match" : "Show match"}
            </button>
          )}
        </div>
      </div>
    </>
  );
}

// The viewer owns its own cursors. Crossing a page boundary leaves the
// underlying grid, selection focus and scroll position untouched.
export function Viewer({
  review,
  session,
  initial,
  index,
  cursors,
  filter,
  close,
  lock,
}: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const request = useRef<AbortController | null>(null);
  const [page, setPage] = useState(initial);
  const [history, setHistory] = useState(cursors);
  const [position, setPosition] = useState(index);
  const [start, setStart] = useState(
    initial.Next
      ? (cursors.length - 1) * initial.Items.length
      : initial.Total - initial.Items.length,
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const photo = page.Items[position];
  const previous = start + position > 0;
  const next = start + position + 1 < page.Total;

  useLayoutEffect(() => {
    const el = dialog.current!;
    el.showModal();
    window.runtime.WindowFullscreen();
    return () => {
      request.current?.abort();
      el.close();
      window.runtime.WindowUnfullscreen();
    };
  }, []);

  async function step(direction: 1 | -1) {
    if (request.current || !(direction === 1 ? next : previous)) return;
    setError(false);
    const n = position + direction;
    if (n >= 0 && n < page.Items.length) {
      setPosition(n);
      return;
    }
    const newHistory =
      direction === 1 ? [...history, page.Next] : history.slice(0, -1);
    const controller = new AbortController();
    request.current = controller;
    setBusy(true);
    try {
      const result = await queue.run(
        () =>
          window.go.main.App.ListPhotos(
            session,
            filter,
            newHistory[newHistory.length - 1],
          ),
        controller.signal,
        true,
      );
      if (controller.signal.aborted) return;
      if (!result.Items.length || result.Total !== page.Total)
        throw Error("Gallery changed");
      setStart(
        direction === 1
          ? start + page.Items.length
          : start - result.Items.length,
      );
      setPosition(direction === 1 ? 0 : result.Items.length - 1);
      setHistory(newHistory);
      setPage(result);
    } catch {
      if (!controller.signal.aborted) setError(true);
    } finally {
      request.current = null;
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopImmediatePropagation();
        close();
        return;
      }
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        e.preventDefault();
        void step(e.key === "ArrowLeft" ? -1 : 1);
      }
    }
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  });
  return (
    <dialog
      ref={dialog}
      className="viewer"
      aria-label="Full-screen photo viewer"
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
    >
      <div className="viewer-top">
        <button onClick={close} title="Back to photos (Esc)">
          <ArrowLeft />
          Back to photos
        </button>
        <span role="status">
          {busy ? "Loading…" : start + position + 1 + " of " + page.Total}
        </span>
        <button onClick={lock}>
          <LockKeyhole />
          Lock vault
        </button>
      </div>
      <Frame review={review} key={photo.ID} session={session} photo={photo} />
      <button
        className="viewer-step prev"
        aria-label="Previous photo"
        disabled={!previous || busy}
        onClick={() => step(-1)}
      >
        <ChevronLeft />
      </button>
      <button
        className="viewer-step next"
        aria-label="Next photo"
        disabled={!next || busy}
        onClick={() => step(1)}
      >
        <ChevronRight />
      </button>
      {error && (
        <div role="alert">
          Unable to load this page. Return to the grid and try again.
        </div>
      )}
    </dialog>
  );
}
