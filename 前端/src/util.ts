export function diffParas(a: string[], b: string[]) {
  // 段落级最长公共子序列,返回 same / del / add 序列
  const n = a.length, m = b.length
  const dp = Array.from({ length: n + 1 }, () => Array(m + 1).fill(0))
  for (let i = n - 1; i >= 0; i--)
    for (let j = m - 1; j >= 0; j--)
      dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
  const out: { t: 'same' | 'del' | 'add'; text: string }[] = []
  let i = 0, j = 0
  while (i < n && j < m) {
    if (a[i] === b[j]) { out.push({ t: 'same', text: a[i] }); i++; j++ }
    else if (dp[i + 1][j] >= dp[i][j + 1]) { out.push({ t: 'del', text: a[i++] }) }
    else out.push({ t: 'add', text: b[j++] })
  }
  while (i < n) out.push({ t: 'del', text: a[i++] })
  while (j < m) out.push({ t: 'add', text: b[j++] })
  return out
}

export const countWords = (paras: string[]) => paras.join('').replace(/\s/g, '').length
export const clock = () => new Date().toTimeString().slice(0, 5)
