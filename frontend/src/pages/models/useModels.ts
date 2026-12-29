import { useEffect, useState } from 'react'
import { api } from '../../desktop'
import { useApp } from '../../store'

export const tasks = ['构思', '续写', '改写', '润色', '剧情推演','大纲规划','前情摘要','一致性检查']
export const money = (amount: number, cur: string) => amount == null ? '费用未知' : cur + ' ' + amount.toLocaleString('zh-CN', { maximumFractionDigits: 9 })

export function useModels() {
  const { prefs, showToast } = useApp()
  const [list, setList] = useState<any[]>([])
  const [defaults, assign] = useState<Record<string, string>>({})
  function load() {
    Promise.all([api.ListProviders(), api.TaskModels()]).then(([rows, map]) => {
      setList(rows)
      assign(map)
    }).catch(e => showToast(String(e)))
  }
  useEffect(load, [])
  return { list, defaults, load, usable: list.filter(p => p.enabled && (!prefs.offline || p.channel === 'local')) }
}
