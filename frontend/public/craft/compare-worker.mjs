import { optimize } from './optimizer.mjs';
import { compare } from './compare.mjs';
import { setLang } from './i18n.mjs';

self.onmessage = ({ data }) => {
  try {
    setLang(data.lang);
    if (data.mode === 'optimize') {
      const result = optimize(data, { onProgress: progress => self.postMessage({ progress }) });
      self.postMessage({ result });
    } else self.postMessage({ rows: compare(data) });
  } catch (error) {
    self.postMessage({ error: error.message });
  }
};
