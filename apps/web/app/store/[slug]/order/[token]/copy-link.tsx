"use client";

import { useState } from "react";
import { Icon } from "../../../../icons";

type Props = { link: string; texts: { copy: string; copied: string; failed: string } };

/** Без JavaScript не показывается, ссылку можно скопировать из адреса. */
export function CopyLink({ link, texts }: Props) {
  const [result, setResult] = useState<"copied" | "failed">();
  return (
    <div className="copy-link">
      <button
        type="button"
        onClick={() =>
          // В небезопасном контексте navigator.clipboard нет.
          Promise.resolve()
            .then(() => navigator.clipboard.writeText(link))
            .then(
              () => setResult("copied"),
              () => setResult("failed"),
            )
        }
      >
        <Icon name="copy" />
        {texts.copy}
      </button>
      <span role="status">{result && texts[result]}</span>
    </div>
  );
}
