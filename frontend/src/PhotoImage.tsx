import { useEffect, useRef, useState } from "react";
import { ImageOff, LoaderCircle } from "lucide-react";
import { imageURL, queue, type Photo } from "./photos";

export function PhotoImage({
  session,
  photo,
  full = false,
  onSize,
}: {
  session: string;
  photo: Photo;
  full?: boolean;
  onSize?: (w: number, h: number) => void;
}) {
  const host = useRef<HTMLSpanElement>(null);
  const [url, setURL] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    let display = "";
    const load = async () => {
      try {
        const image = await queue.run(
          () => window.go.main.App.ReadPhoto(session, photo.ID, full),
          controller.signal,
          full,
        );
        if (controller.signal.aborted) return;
        display = imageURL(image);
        setURL(display);
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      }
    };
    let observer: IntersectionObserver | undefined;
    if (full) void load();
    else {
      observer = new IntersectionObserver(
        (entries) => {
          if (entries.some((e) => e.isIntersecting)) {
            observer?.disconnect();
            void load();
          }
        },
        { rootMargin: "220px" },
      );
      observer.observe(host.current!);
    }
    return () => {
      controller.abort();
      observer?.disconnect();
      if (display) URL.revokeObjectURL(display);
    };
  }, [session, photo.ID, full]);
  return (
    <span ref={host} className="photo-image">
      {failed ? (
        <span className="unavailable">
          <ImageOff />
          Photo unavailable
        </span>
      ) : url ? (
        <img
          src={url}
          alt={full ? photo.Name : ""}
          draggable={false}
          onError={() => setFailed(true)}
          onLoad={(e) =>
            onSize?.(
              e.currentTarget.naturalWidth,
              e.currentTarget.naturalHeight,
            )
          }
        />
      ) : (
        <LoaderCircle className="loading" aria-label="Loading photo" />
      )}
    </span>
  );
}
