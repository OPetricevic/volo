import { useEffect, useRef, useState } from "react";
import { browserDeps, createDictation, type Dictation, type DictationState } from "./dictation";

/** Mic dictation for a text box. onText receives the transcript; the caller decides what to do with it. */
export function useDictation(onText: (text: string) => void) {
  const [state, setState] = useState<DictationState>({ kind: "idle" });
  const textRef = useRef(onText);
  textRef.current = onText;
  const dictation = useRef<Dictation | null>(null);

  useEffect(() => {
    const d = createDictation(browserDeps(), setState, (t) => textRef.current(t));
    dictation.current = d;
    const off = window.volo?.dictation?.onProgress((p) => {
      if (p.phase === "downloading") d.progress(`Downloading speech model ${p.percent}%`);
      else if (p.phase === "loading") d.progress("Loading speech model…");
    });
    return () => {
      off?.();
      d.dispose();
      dictation.current = null;
    };
  }, []);

  return { state, toggle: () => dictation.current?.toggle() };
}
