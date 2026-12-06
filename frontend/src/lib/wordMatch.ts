// Search-as-you-type matching shared by the market's lists: every typed word
// must appear, in any order. Hyphens count as spaces and apostrophes are
// ignored, so "time lost" finds "Time-Lost Ruby" and "kaoms" "Kaom's Heart".
//
// Case is folded the same way whatever language Windows runs in: with the
// system's own rules a Turkish one turns "Intelligence" into "ıntelligence"
// (dotless ı), which "intell" does not find. The two Turkish letters are
// taken for a plain "i", so "ıntell" and "İntell" find it too.
export function fold(text: string) {
  return text
    .toLowerCase()
    .replace(/ı/g, 'i')
    .replace(/̇/g, '') // the dot "İ" leaves behind when lowered
    .replace(/['’]/g, '')
    .replace(/-/g, ' ')
}

export function wordMatcher(query: string): (text: string) => boolean {
  const words = fold(query).split(/\s+/).filter(Boolean)
  return (text) => { const folded = fold(text); return words.every((word) => folded.includes(word)) }
}
