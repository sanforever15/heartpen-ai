export const worlds = ['国家','宗门','地点','规则','技能','境界']
export const layers = ['人际','势力','背景','技能克制']
export const phases = ['埋设','推进','回收','放弃']
export const sectionOptions = (sections: any[]) => sections.map((s,i) => <option key={s.id} value={s.id}>第 {i+1} 章 · {s.title}</option>)
export const choices = (list: any[]) => list.map(e => <option key={e.id} value={e.id}>{e.name} · {e.kind} {e.alias}</option>)
