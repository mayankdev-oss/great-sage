export type Box = { X: number; Y: number; W: number; H: number };
export type Photo = { ID: string; Name: string; Day: string; Match?: Box };
export type FaceProgress = {
  Enabled: boolean;
  Done: number;
  Total: number;
  Failed: number;
  NoFaces: number;
  LowQuality: number;
};
export type Reference = {
  Image: DisplayImage;
  Choices: { Handle: string; Box: Box }[];
};
export type IndexAction = "status" | "enable" | "disable" | "next" | "retry";
export type DateFilter = {
  Face?: string;
  From: string;
  To: string;
  IncludeUndated: boolean;
  UndatedOnly: boolean;
};
export type PhotoPage = {
  Items: Photo[];
  Total: number;
  Next: string;
  Preparing: boolean;
};
export type DisplayImage = { Data: string; Mime: "image/jpeg" | "image/png" };
export interface PhotoBridge {
  FaceIndex(session: string, action: IndexAction): Promise<FaceProgress>;
  ChooseReference(session: string, id: string): Promise<Reference>;
  ClearReference(session: string): Promise<void>;
  WrongPerson(session: string, handle: string, id: string): Promise<void>;
  ListPhotos(
    session: string,
    filter: DateFilter,
    after: string,
  ): Promise<PhotoPage>;
  ReadPhoto(session: string, id: string, full: boolean): Promise<DisplayImage>;
}

export const allDates: DateFilter = {
  From: "",
  To: "",
  IncludeUndated: true,
  UndatedOnly: false,
};
export function describeDay(day: string) {
  if (!day) return "Undated";
  return new Intl.DateTimeFormat("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  }).format(new Date(day + "T00:00:00Z"));
}

export function imageURL(image: DisplayImage) {
  if (image.Mime !== "image/jpeg" && image.Mime !== "image/png")
    throw Error("Unsupported display format");
  const raw = atob(image.Data);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  const blob = new Blob([bytes], { type: image.Mime });
  bytes.fill(0);
  return URL.createObjectURL(blob);
}

// The Go session has a single owner. Run one read at a time and allow
// viewer/navigation requests to skip ahead of queued thumbnail reads.
type Task = () => Promise<void>;
export class PhotoQueue {
  private waiting: Task[] = [];
  private running = false;
  private async drain() {
    if (this.running) return;
    this.running = true;
    while (this.waiting.length) await this.waiting.shift()!();
    this.running = false;
  }
  run<T>(
    fn: () => Promise<T>,
    signal: AbortSignal,
    priority = false,
  ): Promise<T> {
    return new Promise((resolve, reject) => {
      const task = async () => {
        try {
          signal.throwIfAborted();
          const data = await fn();
          signal.throwIfAborted();
          resolve(data);
        } catch (error) {
          reject(error);
        }
      };
      if (priority) this.waiting.unshift(task);
      else this.waiting.push(task);
      void this.drain();
    });
  }
}
export const queue = new PhotoQueue();
