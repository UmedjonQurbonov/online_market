import { languageNames, type Lang } from "../../lib/i18n";
import { getLang, getMessages } from "../../lib/language";
import { setLanguage } from "./actions";

export async function LanguageSwitch() {
  const current = await getLang();
  const t = await getMessages();
  return (
    <form action={setLanguage} className="languages" aria-label={t.language}>
      {(Object.keys(languageNames) as Lang[]).map((lang) => (
        <button
          key={lang}
          name="lang"
          value={lang}
          lang={lang}
          aria-pressed={lang === current}
        >
          {languageNames[lang]}
        </button>
      ))}
    </form>
  );
}
