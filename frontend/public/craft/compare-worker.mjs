import { compare } from './compare.mjs';
import { setLang } from './i18n.mjs';

self.onmessage = ({ data }) => {
  try {
    setLang(data.lang);
    self.postMessage({ rows: compare(data) });
  } catch (error) {
    self.postMessage({ error: error.message });
  }
};
