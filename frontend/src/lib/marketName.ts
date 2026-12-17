// The name the market views show an item by. In Korean the game's name, which
// the Go side sends (internal/app/economy_service.go koreanNames), comes
// first: the trade glossary keeps the Kakao trade site's spelling, which can
// be an older one. The glossary's is for items the game's tables lack.
export function marketName(item: { key: string; name: string; korean?: string }, lang: string, glossary: Map<string, string>): string {
  return lang === 'ko' ? item.korean || glossary.get(item.key) || item.name : item.name
}
