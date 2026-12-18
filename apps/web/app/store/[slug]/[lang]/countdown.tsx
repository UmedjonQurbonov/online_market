"use client";

import { useEffect, useState } from "react";
import { timeLeft } from "../../../../lib/sale";

type Props = {
  endsAt: string;
  labels: {
    /** Дата конца для тех, у кого отсчёта нет. Функцию клиенту не передать. */
    until: string;
    left: string;
    days: string;
    hours: string;
    minutes: string;
    seconds: string;
    over: string;
  };
};

/**
 * Сколько осталось до конца акции, с секундами. Без JavaScript и до первого
 * обновления видна дата конца.
 */
export function Countdown({ endsAt, labels }: Props) {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    // Первое значение - сразу после загрузки: на сервере время другое.
    const tick = () => setNow(Date.now());
    const first = setTimeout(tick, 0);
    const timer = setInterval(tick, 1000);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  }, []);
  const { until } = labels;
  if (now === null) return <p className="countdown">{until}</p>;
  const left = timeLeft(endsAt, now);
  if (left.over) return <p className="countdown">{labels.over}</p>;
  const parts: [number, string][] = [
    [left.days, labels.days],
    [left.hours, labels.hours],
    [left.minutes, labels.minutes],
    [left.seconds, labels.seconds],
  ];
  return (
    // role="timer" не объявляет каждое изменение: экранная лупа и чтец не отвлекаются.
    <p className="countdown" role="timer" title={until}>
      <span className="hidden">{labels.left} </span>
      {parts.map(([value, unit]) => (
        <span key={unit} className="countdown-part">
          <strong>{String(value).padStart(2, "0")}</strong>
          <small>{unit}</small>
        </span>
      ))}
    </p>
  );
}
