import logo from "../../docs/assets/logo.svg";
import { Review, useReview } from "./Review";
import { People } from "./People";
import { Viewer } from "./Viewer";
import { useEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  CalendarDays,
  FolderCog,
  GalleryHorizontalEnd,
  Check,
  Images,
  Import,
  LockKeyhole,
  SlidersHorizontal,
  ScanFace,
  X,
} from "lucide-react";
import {
  allDates,
  describeDay,
  queue,
  type DateFilter,
  type PhotoPage,
} from "./photos";
import { PhotoImage } from "./PhotoImage";
import { visibleError } from "./errors";
import "./gallery.css";

type Props = {
  play: (seconds: number) => void;
  session: string;
  folder: string;
  lock: () => void;
  manage: () => void;
  importFolder: () => void;
  summary: string;
};
const empty: PhotoPage = { Items: [], Next: "", Total: 0, Preparing: false };

function DateControls({
  filter,
  apply,
}: {
  filter: DateFilter;
  apply: (f: DateFilter) => void;
}) {
  const [draft, setDraft] = useState(filter);
  const invalid = !!draft.From && !!draft.To && draft.From > draft.To;
  return (
    <form
      className="filters"
      onSubmit={(e) => {
        e.preventDefault();
        if (!invalid) apply(draft);
      }}
    >
      <label>
        From
        <input
          type="date"
          value={draft.From}
          onChange={(e) => setDraft({ ...draft, From: e.target.value })}
        />
      </label>
      <label>
        Through
        <input
          type="date"
          value={draft.To}
          onChange={(e) => setDraft({ ...draft, To: e.target.value })}
        />
      </label>
      <label className="include">
        <input
          type="checkbox"
          checked={draft.IncludeUndated}
          onChange={(e) =>
            setDraft({ ...draft, IncludeUndated: e.target.checked })
          }
        />
        Include undated
      </label>
      <button className="gallery-btn solid" disabled={invalid}>
        Apply
      </button>
      <button type="button" className="link" onClick={() => apply(allDates)}>
        Reset
      </button>
      {invalid && (
        <span role="alert">
          The end date must be on or after the start date.
        </span>
      )}
    </form>
  );
}

export function Gallery({
  play,
  session,
  folder,
  lock,
  manage,
  importFolder,
  summary,
}: Props) {
  const review = useReview(session);
  const [reviewing, setReviewing] = useState(false);
  const [people, setPeople] = useState(false);
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<{ id: string }>();
  const [filter, setFilter] = useState(allDates);
  const [selected, setSelected] = useState<number>();
  const scrollPosition = useRef(0);
  const [editing, setEditing] = useState(false);
  const [history, setHistory] = useState([""]);
  const [page, setPage] = useState(empty);
  const [busy, setBusy] = useState("Loading photos…");
  const [error, setError] = useState("");
  const [message, setMessage] = useState(summary);
  const grid = useRef<HTMLDivElement>(null);
  const [retry, setRetry] = useState(0);
  const after = history[history.length - 1];
  const filtered = !!filter.From || !!filter.To || !filter.IncludeUndated;
  const range = [
    filter.From ? describeDay(filter.From) : "Earliest",
    filter.To ? describeDay(filter.To) : "Latest",
  ].join(" – ");

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    async function load() {
      setPage(empty);
      setError("");
      setBusy("Loading photos…");
      try {
        while (!signal.aborted) {
          const result = await queue.run(
            () => window.go.main.App.ListPhotos(session, filter, after),
            signal,
            true,
          );
          if (signal.aborted) return;
          if (result.Preparing) {
            setBusy("Reading capture dates from older photos…");
            continue;
          }
          setPage(result);
          setBusy("");
          grid.current?.scrollTo(0, 0);
          break;
        }
      } catch (e) {
        if (!signal.aborted) {
          setBusy("");
          setError(visibleError(e) || "Unable to read photos");
        }
      }
    }
    void load();
    return () => controller.abort();
  }, [session, filter, after, retry]);

  function changeFace(face: string) {
    setEditing(false);
    setHistory([""]);
    setFilter((prev) => ({ ...prev, Face: face }));
  }
  function togglePeople() {
    if (people) {
      setPicking(false);
      setPicked(undefined);
      changeFace("");
    }
    setPeople(!people);
  }
  async function wrong(id: string) {
    if (!filter.Face) return;
    try {
      await queue.run(
        () => window.go.main.App.WrongPerson(session, filter.Face!, id),
        new AbortController().signal,
        true,
      );
      setHistory([""]);
      setRetry((n) => n + 1);
    } catch (e) {
      setError(visibleError(e));
    }
  }
  function apply(f: DateFilter) {
    setEditing(false);
    setHistory([""]);
    setFilter({ ...f, Face: filter.Face });
  }
  const next = () => setHistory([...history, page.Next]);
  const previous = () => setHistory(history.slice(0, -1));
  return (
    <div className="gallery">
      <div className="gallery-top">
        <div className="gallery-brand">
          <img src={logo} alt="" />
          Family Vault
        </div>
        <span className="folder-label" title={folder}>
          {folder}
        </span>
        <button className="family-link" onClick={() => setReviewing(true)}>
          <GalleryHorizontalEnd />
          Slideshow<span>{review.items.length}</span>
        </button>
        <button onClick={manage}>
          <FolderCog />
          Vault tools
        </button>
        <button className="lock" onClick={lock}>
          <LockKeyhole />
          Lock vault
        </button>
      </div>
      <div className="browse" ref={grid}>
        <div className="gallery-heading">
          <h1>{filter.Face ? "Matches" : "Photos"}</h1>
          {!busy && !error && (
            <span className="photo-count">{page.Total.toLocaleString()}</span>
          )}
          <button
            className="gallery-btn person-toggle"
            aria-pressed={people}
            onClick={togglePeople}
          >
            <ScanFace />
            Find a person
          </button>
          <button className="gallery-btn solid" onClick={importFolder}>
            <Import />
            Import folder
          </button>
        </div>
        {people && (
          <People
            session={session}
            selected={filter.Face || ""}
            change={changeFace}
            picking={picking}
            pick={setPicking}
            picked={picked}
            close={togglePeople}
          />
        )}
        <div className="filter-line">
          <button
            className={!filter.UndatedOnly ? "active" : ""}
            aria-pressed={!filter.UndatedOnly}
            onClick={() => apply({ ...filter, UndatedOnly: false })}
          >
            {filter.Face ? "Ranked results" : "Library"}
          </button>
          <button
            className={filter.UndatedOnly ? "active" : ""}
            aria-pressed={filter.UndatedOnly}
            onClick={() => apply({ ...filter, UndatedOnly: true })}
          >
            Undated
          </button>
          {!filter.UndatedOnly && (
            <button
              className="date-button"
              aria-expanded={editing}
              onClick={() => setEditing(!editing)}
            >
              <CalendarDays />
              {filtered
                ? filter.From || filter.To
                  ? range
                  : "Dated only"
                : "Capture dates"}
              <SlidersHorizontal />
            </button>
          )}
        </div>
        {editing && <DateControls filter={filter} apply={apply} />}
        {message && (
          <div role="status" className="gallery-note">
            {message}
            <button
              aria-label="Dismiss import summary"
              onClick={() => setMessage("")}
            >
              <X />
            </button>
          </div>
        )}
        {busy ? (
          <div className="gallery-empty" role="status">
            {busy}
          </div>
        ) : error ? (
          <div className="gallery-empty" role="alert">
            {error}
            <button className="link" onClick={() => setRetry(retry + 1)}>
              Try again
            </button>
          </div>
        ) : page.Total === 0 ? (
          <div className="gallery-empty">
            <Images />
            <h2>
              {filter.Face
                ? "No likely matches"
                : filter.UndatedOnly
                  ? "No undated photos"
                  : filtered
                    ? "No photos in this range"
                    : "Your library is empty"}
            </h2>
            {filter.Face ? (
              <button className="link" onClick={togglePeople}>
                Return to library
              </button>
            ) : filter.UndatedOnly || filtered ? (
              <button className="link" onClick={() => apply(allDates)}>
                Show all photos
              </button>
            ) : (
              <button className="link" onClick={importFolder}>
                Import a folder
              </button>
            )}
          </div>
        ) : (
          <>
            {([false, true] as const).map((undated) => {
              const items = filter.Face
                ? undated
                  ? []
                  : page.Items
                : page.Items.filter((p) => !p.Day === undated);
              if (!items.length) return null;
              return (
                <div key={String(undated)} className="photo-group">
                  {undated && !filter.UndatedOnly && <h2>Undated</h2>}
                  <div className="photo-grid">
                    {items.map((photo) => (
                      <div key={photo.ID} className="result">
                        <button
                          className="tile"
                          onClick={() => {
                            if (picking) {
                              setPicked({ id: photo.ID });
                              grid.current?.scrollTo(0, 0);
                              return;
                            }
                            scrollPosition.current =
                              grid.current?.scrollTop ?? 0;
                            setSelected(page.Items.indexOf(photo));
                          }}
                          aria-label={
                            (picking ? "Use reference " : "Open ") +
                            photo.Name +
                            ", " +
                            describeDay(photo.Day)
                          }
                        >
                          <PhotoImage session={session} photo={photo} />
                          {review.items.some((p) => p.ID === photo.ID) && (
                            <span
                              className="selected-slide"
                              title="In slideshow"
                            >
                              <Check />
                            </span>
                          )}
                          <span className="tile-name" title={photo.Name}>
                            {photo.Name}
                          </span>
                          {(photo.Day || filter.Face) && (
                            <span className="tile-day">
                              {describeDay(photo.Day)}
                            </span>
                          )}
                        </button>
                        {filter.Face && (
                          <button
                            className="wrong link"
                            onClick={() => wrong(photo.ID)}
                          >
                            <X />
                            Wrong person
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              );
            })}
            {(after || page.Next) && (
              <div className="pager">
                <button
                  className="gallery-btn"
                  disabled={!after}
                  onClick={previous}
                >
                  <ArrowLeft />
                  Previous
                </button>
                <span>Page {history.length}</span>
                <button
                  className="gallery-btn"
                  disabled={!page.Next}
                  onClick={next}
                >
                  Next
                  <ArrowRight />
                </button>
              </div>
            )}
          </>
        )}
      </div>
      {reviewing && (
        <Review
          play={play}
          session={session}
          review={review}
          close={() => setReviewing(false)}
          lock={lock}
        />
      )}
      {selected !== undefined && page.Items[selected] && (
        <Viewer
          review={review}
          session={session}
          initial={page}
          cursors={history}
          filter={filter}
          index={selected}
          lock={lock}
          close={() => {
            setSelected(undefined);
            requestAnimationFrame(() =>
              grid.current?.scrollTo(0, scrollPosition.current),
            );
          }}
        />
      )}
    </div>
  );
}
