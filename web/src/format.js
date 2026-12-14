import { L, locale } from './i18n.js'

const WEI = 10n ** 18n

// formatCoin turns a decimal wei string into PQC with up to `dp` decimals.
export function formatCoin(wei, dp = 6) {
  if (wei == null) return '—'
  let v = BigInt(wei)
  const neg = v < 0n
  if (neg) v = -v
  const whole = v / WEI
  let frac = (v % WEI).toString().padStart(18, '0').slice(0, dp).replace(/0+$/, '')
  if (frac === '' && v % WEI !== 0n) frac = '0'.repeat(dp - 1) + '1' // tiny but non-zero: show it exists
  const s = whole.toLocaleString('en-US') + (frac ? '.' + frac : '')
  return (neg ? '-' : '') + s
}

// formatUnits renders a raw token amount with the token's decimals.
export function formatUnits(raw, decimals = 18, dp = 6) {
  if (raw == null) return '—'
  const v = BigInt(raw)
  const base = 10n ** BigInt(decimals)
  const whole = v / base
  let frac = decimals ? (v % base).toString().padStart(decimals, '0').slice(0, dp).replace(/0+$/, '') : ''
  if (frac === '' && v % base !== 0n) frac = '0'.repeat(Math.max(0, Math.min(dp, decimals) - 1)) + '1'
  return whole.toLocaleString('en-US') + (frac ? '.' + frac : '')
}

export function formatGwei(wei) {
  if (wei == null) return '—'
  const g = Number(BigInt(wei)) / 1e9
  return g.toLocaleString('en-US', { maximumFractionDigits: 4 })
}

export const num = (n) => (n == null ? '—' : Number(n).toLocaleString('en-US'))

export function short(h, a = 10, b = 8) {
  if (!h) return ''
  return h.length > a + b + 1 ? `${h.slice(0, a)}…${h.slice(-b)}` : h
}

export function ago(ts) {
  const s = Math.max(0, Math.floor(Date.now() / 1000 - ts))
  const unit = (n, zh, en) => L(`${n} ${zh}前`, `${n} ${en}${n === 1 ? '' : 's'} ago`)
  if (s < 60) return unit(s, '秒', 'sec')
  if (s < 3600) return unit(Math.floor(s / 60), '分钟', 'min')
  if (s < 86400) return unit(Math.floor(s / 3600), '小时', 'hour')
  return unit(Math.floor(s / 86400), '天', 'day')
}

export function dateTime(ts) {
  return new Date(ts * 1000).toLocaleString(locale(), { hour12: false })
}

export function bytes(n) {
  if (n == null) return '—'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

const KINDS = {
  transfer: ['转账', 'Transfer'], call: ['合约调用', 'Contract call'], create: ['合约创建', 'Contract creation'],
  valset: ['验证者变更', 'Validator change'], evidence: ['双签证据', 'Double-sign evidence'],
}
const EVENTS = { add: ['加入', 'Added'], remove: ['移除', 'Removed'], slash: ['罚没并关押', 'Slashed & jailed'] }
const SYSTEMS = {
  '0x000000000000000000000000000000000000fa01': ['验证者变更系统合约', 'Validator-set system contract'],
  '0x000000000000000000000000000000000000fa02': ['手续费池', 'Fee pool'],
  '0x000000000000000000000000000000000000fa03': ['保证金账户', 'Bond account'],
  '0x000000000000000000000000000000000000fa04': ['奖励记录', 'Reward ledger'],
  '0x000000000000000000000000000000000000fa05': ['双签证据', 'Double-sign evidence'],
  '0x0000000000000000000000000000000000000901': ['SLH-DSA 验签预编译', 'SLH-DSA verify precompile'],
}
const pick = (m, k) => (m[k] ? L(...m[k]) : undefined)

// kindName / eventName / systemName return the label in the current language.
export const kindName = (k) => pick(KINDS, k) || k
export const eventName = (k) => pick(EVENTS, k) || k
export const systemName = (addr) => (addr ? pick(SYSTEMS, addr.toLowerCase()) : undefined)
