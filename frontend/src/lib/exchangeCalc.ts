// The economy tab's converter: amounts of one currency in another at the
// listed prices (each price in the same unit, e.g. Exalted Orbs). The idea
// of a converter beside arbitrage hints is Arbiter's
// (https://github.com/Shazambom/Arbiter, MIT).

/** How many of `to` an amount of `from` is worth; null when a price is missing. */
export function convert(amount: number, fromPrice: number, toPrice: number): number | null {
  if (!Number.isFinite(amount) || !(fromPrice > 0) || !(toPrice > 0)) return null
  return (amount * fromPrice) / toPrice
}

/** Both directions of a pair: 1 from = forward to, 1 to = back from. */
export function pairRates(fromPrice: number, toPrice: number): { forward: number; back: number } | null {
  const forward = convert(1, fromPrice, toPrice)
  const back = convert(1, toPrice, fromPrice)
  return forward === null || back === null ? null : { forward, back }
}

/**
 * A number shown with enough digits to tell small rates apart (0.0042)
 * without long tails on large ones (1,234.5).
 */
export function rounded(value: number): number {
  if (!Number.isFinite(value) || value === 0) return value
  const digits = Math.max(0, 3 - Math.floor(Math.log10(Math.abs(value))))
  const f = 10 ** Math.min(digits, 8)
  return Math.round(value * f) / f
}
