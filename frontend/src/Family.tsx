import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  Monitor,
  Play,
  Pause,
  LockKeyhole,
  ChevronLeft,
  ChevronRight,
  RefreshCw,
} from "lucide-react";
import { imageURL, queue, type DisplayImage } from "./photos";
import "./family.css";

type Target = { Ticket: string; Label: string };
type Slide = {
  Number: number;
  Total: number;
  Seconds: number;
  Image: DisplayImage;
};
export interface ShowBridge {
  PrepareShow(session: string): Promise<Target>;
  StartShow(session: string, ticket: string, seconds: number): Promise<Slide>;
  Step(session: string, direction: number): Promise<Slide>;
  PauseShow(session: string, paused: boolean): Promise<void>;
}
type Props = { session: string; seconds: number; lock: () => void };

// A separate holding screen lets the owner move the window before confirming.
// No gallery, review thumbnails or reference image is mounted here.
export function Family(props: Props) {
  const [target, setTarget] = useState<Target>();
  const [ticket, setTicket] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (ticket) return;
    const c = new AbortController();
    const api = window.go.main.App;
    setTarget(undefined);
    setFailed(false);
    void queue
      .run(() => api.PrepareShow(props.session), c.signal)
      .then((t) => {
        if (!c.signal.aborted) setTarget(t);
      })
      .catch(() => {
        if (!c.signal.aborted) setFailed(true);
      });
    return () => c.abort();
  }, [props.session, refresh, ticket]);
  if (ticket) return <Player {...props} ticket={ticket} />;
  return (
    <div className="holding">
      <div>
        <Monitor />
        <h1>Confirm the screen</h1>
        <p>
          Move this window to the screen you want to use, then refresh. Check
          for mirrored displays before playing.
        </p>
        <div className="target">
          <strong role="status">
            {target?.Label ||
              (failed ? "Display unavailable" : "Checking display…")}
          </strong>
          <button
            aria-label="Refresh display"
            onClick={() => setRefresh((n) => n + 1)}
          >
            <RefreshCw />
          </button>
        </div>
        <button
          disabled={!target}
          className="play-here"
          onClick={() => target && setTicket(target.Ticket)}
        >
          <Play />
          Play on this screen
        </button>
        <p>
          Space pauses, arrows change photos and Escape locks the vault. The
          show plays once and locks at the end or after 30 minutes.
        </p>
        <button onClick={props.lock}>
          <LockKeyhole />
          Cancel and lock
        </button>
      </div>
    </div>
  );
}

type Controls = {
  step: (d: number) => void;
  pause: () => void;
  wake: () => void;
};
function Player({
  session,
  seconds,
  ticket,
  lock,
}: Props & { ticket: string }) {
  const [slide, setSlide] = useState<{
    url: string;
    number: number;
    total: number;
  }>();
  const [paused, setPaused] = useState(false);
  const [visible, setVisible] = useState(true);
  const [busy, setBusy] = useState(true);
  const controls = useRef<Controls>(null);
  const stage = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const api = window.go.main.App;
    let timer = 0,
      hide = 0,
      deadline = 0,
      remaining = 0;
    let stopped = false,
      working = false,
      number = 0,
      total = 0,
      paused = false;
    const urls = new Set<string>();
    function end() {
      if (stopped) return;
      stopped = true;
      if (stage.current) stage.current.style.visibility = "hidden";
      lock();
    }
    function wake() {
      clearTimeout(hide);
      setVisible(true);
      if (!paused) hide = window.setTimeout(() => setVisible(false), 2600);
    }
    function arm() {
      if (paused || stopped) return;
      deadline = performance.now() + remaining;
      timer = window.setTimeout(() => step(1), remaining);
    }
    async function load(direction: number) {
      if (working || stopped) return;
      working = true;
      setBusy(true);
      clearTimeout(timer);
      try {
        const next = await queue.run(
          () =>
            direction
              ? api.Step(session, direction)
              : api.StartShow(session, ticket, seconds),
          signal,
          true,
        );
        if (stopped) return;
        if (
          next.Number !== number + (direction || 1) ||
          next.Number > next.Total ||
          (number && next.Total !== total) ||
          next.Seconds !== seconds
        )
          throw Error();
        const url = imageURL(next.Image);
        urls.add(url);
        const img = new Image();
        img.src = url;
        await img.decode();
        if (stopped) return;
        number = next.Number;
        total = next.Total;
        setSlide({ number, total, url });
        // Retain the old frame only through the handoff to the decoded one.
        for (const old of urls)
          if (old !== url) {
            URL.revokeObjectURL(old);
            urls.delete(old);
          }
        remaining = seconds * 1000;
        setBusy(false);
        working = false;
        arm();
      } catch {
        end();
      }
    }
    function step(d: number) {
      if (working || stopped || !number || (d < 0 && number === 1)) return;
      if (d === 1 && number === total) {
        end();
        return;
      }
      void load(d);
    }
    async function pause() {
      if (working || stopped || !number) return;
      working = true;
      setBusy(true);
      clearTimeout(timer);
      if (!paused) remaining = Math.max(0, deadline - performance.now());
      paused = !paused;
      setPaused(paused);
      wake();
      try {
        await queue.run(() => api.PauseShow(session, paused), signal, true);
        if (stopped) return;
        working = false;
        setBusy(false);
        arm();
      } catch {
        end();
      }
    }
    function key(e: KeyboardEvent) {
      if (!["Escape", "ArrowLeft", "ArrowRight", " "].includes(e.key)) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      if (e.repeat) return;
      wake();
      if (e.key === "Escape") end();
      else if (e.key === " ") void pause();
      else step(e.key === "ArrowLeft" ? -1 : 1);
    }
    function hideIfHidden() {
      if (document.hidden) end();
    }
    async function begin() {
      try {
        window.runtime.WindowFullscreen();
        const until = performance.now() + 3000;
        while (!stopped && !(await window.runtime.WindowIsFullscreen())) {
          if (performance.now() >= until) throw Error();
          await new Promise((r) => setTimeout(r, 50));
        }
        if (stopped) return;
        await load(0);
        if (!stopped) wake();
      } catch {
        end();
      }
    }
    controls.current = { step, pause, wake };
    window.addEventListener("keydown", key, true);
    document.addEventListener("visibilitychange", hideIfHidden);
    void begin();
    return () => {
      stopped = true;
      controller.abort();
      controls.current = null;
      clearTimeout(timer);
      clearTimeout(hide);
      window.removeEventListener("keydown", key, true);
      document.removeEventListener("visibilitychange", hideIfHidden);
      for (const url of urls) URL.revokeObjectURL(url);
      window.runtime.WindowUnfullscreen();
    };
  }, [session, ticket, seconds]);
  return (
    <div
      ref={stage}
      className={"player" + (visible ? "" : " quiet")}
      onPointerMove={() => controls.current?.wake()}
      onPointerDown={() => controls.current?.wake()}
      onContextMenu={(e) => e.preventDefault()}
    >
      {slide && <img src={slide.url} alt="" draggable={false} onError={lock} />}
      <div className="transport" onFocus={() => controls.current?.wake()}>
        <button
          disabled={busy || !slide || slide.number === 1}
          aria-label="Previous slide"
          onClick={() => controls.current?.step(-1)}
        >
          <ChevronLeft />
        </button>
        <button
          className="toggle-play"
          disabled={busy}
          aria-label={paused ? "Resume slideshow" : "Pause slideshow"}
          onClick={() => controls.current?.pause()}
        >
          {paused ? <Play /> : <Pause />}
        </button>
        <button
          disabled={busy || !slide || slide.number === slide.total}
          aria-label="Next slide"
          onClick={() => controls.current?.step(1)}
        >
          <ChevronRight />
        </button>
        <span role="status">
          {slide ? slide.number + " / " + slide.total : ""}
        </span>
        <button className="end-show" onClick={lock}>
          <LockKeyhole />
          End and lock
        </button>
      </div>
    </div>
  );
}
