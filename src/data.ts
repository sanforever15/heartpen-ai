// 《雾港》示例数据,对应文档中的评审示例

export const MODULES = [
  { id: 'creation', name: '创作中心', pages: [['C01', '作品书架'], ['C03', '章节写作台'], ['C04', '大纲与目录'], ['C05', '版本对比与恢复']] },
  { id: 'ai', name: 'AI 对话', pages: [['A01', '对话工作区'], ['A04', '改稿审阅'], ['A05', '剧情推演']] },
  { id: 'world', name: '世界观', pages: [['W01', '设定总览'], ['W03', '世界历史'], ['W04', '世界地图'], ['W05', '力量体系']] },
  { id: 'people', name: '人物中心', pages: [['H01', '人物名册'], ['H02', '人物档案'], ['H03', '成长对比']] },
  { id: 'graph', name: '知识图谱', pages: [['G01', '关系图谱'], ['G04', '关系列表']] },
  { id: 'library', name: '灵感素材库', pages: [['L01', '小说搜索'], ['L04', '拆书分析'], ['L05', '素材卡']] },
  { id: 'memory', name: '智能记忆', pages: [['M01', '前情摘要'], ['M03', '伏笔追踪'], ['M04', '一致性检查']] },
  { id: 'models', name: '模型中心', pages: [['P01', '厂商与连接'], ['P03', '任务模型'], ['P04', '费用与预算']] },
] as const

export const CHAPTER_TITLE = '第十二章 雨夜'

export const CHAPTER_12: string[] = [
  '雨从戌时下起,一开始只是港口栈桥上的几点凉意,到子时已经压住了整座雾港。沈砚站在北门外的货棚下,听着雨点敲在油布上,像有人在远处一下一下数着他的呼吸。',
  '魏烬没有带灯。他从潮汐台的阴影里走出来,蓑衣上滴着水,手里那柄无鞘的窄刀却干干净净,仿佛雨根本不敢落上去。',
  '“你来得比我想的早。”魏烬说,“听火诀在雨里是废的,这一点,你师父没告诉过你?”',
  '沈砚没有答话。他的右手按在腰侧,指节被潮气泡得发白。凝潮术在雨夜里本该占尽便宜,可他清楚,自己撑不过三十息,而三十息之后,陆遥若还没有出现……他不愿往下想。',
  '货棚的木梁在风里吱呀作响。沈砚抬头看了一眼,忽然明白了什么。他后退半步,左手探入袖中,摸到了那枚半旧的信物——那是上一章,他在师父坟前许下誓言时留下的。',
  '刀光先到。沈砚侧身,木梁轰然坠下,积在棚顶的雨水倾泻成幕,魏烬的刀势被迫偏了半寸。就是这半寸,足够了。',
]

export const CHAPTER_12_R16: string[] = [
  CHAPTER_12[0],
  CHAPTER_12[1],
  '“你来得比我想的早。”魏烬说,“听火诀在雨里没什么用处,你师父没教过你?”',
  CHAPTER_12[3],
  CHAPTER_12[4],
]

export const VOLUMES = [
  { id: 'v1', title: '第一卷 雾起', chapters: [
    { no: 1, title: '归港', words: 3120, status: '定稿' },
    { no: 5, title: '宿敌', words: 3480, status: '定稿' },
    { no: 9, title: '听火', words: 3890, status: '定稿' },
    { no: 10, title: '夜航', words: 3302, status: '定稿' },
    { no: 11, title: '誓言', words: 3655, status: '定稿' },
    { no: 12, title: '雨夜', words: 0, status: '草稿' },
    { no: 13, title: '暗潮', words: 0, status: '计划' },
  ] },
  { id: 'v2', title: '第二卷 潮落', chapters: [
    { no: 14, title: '烬门', words: 0, status: '计划' },
    { no: 15, title: '旧账', words: 0, status: '计划' },
  ] },
]

export const OUTLINE: Record<number, { goal: string; plan: number }> = {
  9: { goal: '沈砚习得听火诀,师父留下半卷残谱', plan: 4000 },
  11: { goal: '师父坟前立誓:护住雾港,不让烬门入城', plan: 3500 },
  12: { goal: '雨夜决斗:凝潮术与魏烬的刀,陆遥迟迟未至', plan: 3600 },
  13: { goal: '陆遥暗投烬门(仅作者可知),沈砚毫无察觉', plan: 3500 },
  14: { goal: '烬门据点潮汐台,沈砚潜入', plan: 3800 },
  15: { goal: '顾青螺揭开港务司旧账', plan: 3600 },
}

export type Candidate = {
  key: string
  name: string
  summary: string
  paras: string[]
  facts: { id: string; text: string; kind: 'confirmed' | 'inferred'; reason: string }[]
}

export const CANDIDATES: Candidate[] = [
  {
    key: 'A',
    name: '版本 A · 拆棚引雨',
    summary: '沈砚拆下货棚木梁,借雨水挡住魏烬的刀,以智取胜。',
    paras: [
      '货棚的木梁在风里吱呀作响。沈砚抬头,忽然想起师父说过的话:雨水不是敌人,是还没被借走的力气。他左手探入袖中,握住那枚半旧的信物,右手猛地抽出了棚柱下的楔子。',
      '刀光先到。沈砚贴地翻滚,身后木梁轰然坠下,积在棚顶的雨水倾泻成幕,魏烬的刀势被迫偏了半寸。凝潮术顺着雨幕涌起,三十息的极限,第一次被他生生撑到了四十息。',
      '魏烬收刀后退,蓑衣上第一次落满了雨。“你没有等任何人。”他说。沈砚没有回答——他确实在等,等的那个人,直到最后也没有出现。',
    ],
    facts: [
      { id: 'f-a1', text: '沈砚拆下货棚木梁,借积水逼偏魏烬的刀势', kind: 'confirmed', reason: '正文明确描写,可定位到本章第 2 段' },
      { id: 'f-a2', text: '凝潮术在雨中的持续时间由三十息延长到四十息', kind: 'confirmed', reason: '正文写明数字,与上文三十息对照' },
      { id: 'f-a3', text: '陆遥已经叛逃烬门', kind: 'inferred', reason: 'AI 由“等的人始终没有出现”推断,正文并无直接证据' },
    ],
  },
  {
    key: 'B',
    name: '版本 B · 借雨遁走',
    summary: '沈砚不求胜,借雨幕与夜色撤向栈桥。',
    paras: [
      '货棚的木梁在风里吱呀作响。沈砚没有再看魏烬的刀,他把信物按进掌心,转身冲进雨里。',
      '凝潮术在脚下铺开一层薄薄的水幕,栈桥的木板湿滑如油,他踩着每一道水纹向前,魏烬的脚步声被雨吞没,只剩刀锋破风的细响,一下,又一下,始终差着半尺。',
      '直到栈桥尽头的雾灯亮起,他才敢回头。雨幕空空荡荡,魏烬站在远处,没有追来。',
    ],
    facts: [
      { id: 'f-b1', text: '沈砚在雨夜放弃决斗,经栈桥撤退', kind: 'confirmed', reason: '正文明确描写' },
      { id: 'f-b2', text: '魏烬没有追击(原因未交代)', kind: 'inferred', reason: '正文只写“没有追来”,动机为 AI 补全' },
    ],
  },
]

export const SEED_FACTS = [
  { id: 'sf1', text: '沈砚在师父坟前立誓护住雾港', chapter: 11, status: 'confirmed', source: '第 11 章 · 第 7 段' },
  { id: 'sf2', text: '沈砚于第 9 章习得听火诀', chapter: 9, status: 'confirmed', source: '第 9 章 · 第 3 段' },
  { id: 'sf3', text: '北门至潮汐台步行单程两刻钟', chapter: 3, status: 'confirmed', source: '第 3 章 · 第 5 段' },
  { id: 'sf4', text: '魏烬为烬门首领', chapter: 5, status: 'confirmed', source: '第 5 章 · 第 2 段' },
] as { id: string; text: string; chapter: number; status: 'confirmed' | 'pending' | 'rejected'; source: string }[]

export const BOOKS = [
  { id: 'b1', title: '雾港', genre: '玄幻 · 港城', mode: '长篇', words: 186420, target: 1200000, edited: '今天 21:38', cover: '#2d3b46', summary: '潮汐与雾锁住的港城里,守夜人沈砚与烬门的旧怨。', locked: false },
  { id: 'b2', title: '灯下客', genre: '悬疑', mode: '中长篇', words: 64210, target: 200000, edited: '3 天前', cover: '#6b3a2e', summary: '一盏灯、三位客人、一桩十年前的旧案。', locked: false },
  { id: 'b3', title: '青檐', genre: '短篇 · 古风', mode: '短篇', words: 8120, target: 12000, edited: '上周', cover: '#3f5d52', summary: '雨檐下的一次重逢。', locked: true },
]

export const ARCHIVED = [
  { id: 'x1', title: '旧稿·山海谣', words: 22800, when: '2026-09-02 移入', type: '归档' },
  { id: 'x2', title: '测试作品', words: 1200, when: '2026-12-20 移入', type: '回收站' },
]

export const PROVIDERS_SEED = [
  { id: 'pv1', name: 'Claude', kind: '云端', channel: 'claude', model: 'Claude Sonnet', status: 'ok', price: 0.12, purpose: '正文生成', note: '已连通 · 支持流式与结构化输出' },
  { id: 'pv2', name: '星河网关(兼容服务)', kind: '云端', channel: 'compat', model: 'galaxy-chat-72b', status: 'ok', price: null as number | null, purpose: '核对与提取', note: '已连通 · 单价未知' },
  { id: 'pv3', name: 'Codex', kind: '本机启动', channel: 'codex', model: '未选择', status: 'missing', price: 0.1, purpose: '—', note: '未检测到本机安装。本机启动后仍可能联网' },
  { id: 'pv4', name: '本地模型(Qwen)', kind: '本机', channel: 'local', model: 'qwen2.5-14b-q4', status: 'off', price: 0, purpose: '—', note: '已禁用 · 离线生成需先启用' },
]

export type Edge = {
  id: string; from: string; to: string; label: string; layer: '人际' | '势力' | '背景' | '技能克制'
  directed: boolean; start: number; cond?: string; evidence: string; chapterRef: string
  known?: { author: number; reader: number; shen: number }
}

export const NODES: { id: string; name: string; type: '人物' | '组织' | '地点' | '技能'; x: number; y: number }[] = [
  { id: 'shen', name: '沈砚', type: '人物', x: 330, y: 210 },
  { id: 'lu', name: '陆遥', type: '人物', x: 140, y: 150 },
  { id: 'gu', name: '顾青螺', type: '人物', x: 170, y: 330 },
  { id: 'wei', name: '魏烬', type: '人物', x: 560, y: 140 },
  { id: 'jin', name: '烬门', type: '组织', x: 610, y: 280 },
  { id: 'gang', name: '港务司', type: '组织', x: 330, y: 60 },
  { id: 'chao', name: '潮汐台', type: '地点', x: 470, y: 360 },
  { id: 'ning', name: '凝潮术', type: '技能', x: 330, y: 360 },
  { id: 'ting', name: '听火诀', type: '技能', x: 480, y: 240 },
  { id: 'lie', name: '烈焰刀势', type: '技能', x: 600, y: 40 },
]

export const EDGES: Edge[] = [
  { id: 'e1', from: 'shen', to: 'lu', label: '同门挚友', layer: '人际', directed: false, start: 1, evidence: '“他们自幼在同一盏灯下习字。”', chapterRef: '第 1 章 · 第 4 段' },
  { id: 'e2', from: 'shen', to: 'gu', label: '旧识', layer: '人际', directed: false, start: 2, evidence: '顾青螺递来那把旧伞,“你还是不爱带伞。”', chapterRef: '第 2 章 · 第 9 段' },
  { id: 'e3', from: 'shen', to: 'wei', label: '宿敌', layer: '人际', directed: false, start: 5, evidence: '魏烬的刀停在沈砚喉前一寸,“下次不会再停。”', chapterRef: '第 5 章 · 第 12 段' },
  { id: 'e4', from: 'shen', to: 'gang', label: '受聘守夜人', layer: '势力', directed: true, start: 1, evidence: '港务司的聘书压在门缝下。', chapterRef: '第 1 章 · 第 6 段' },
  { id: 'e5', from: 'gu', to: 'gang', label: '任职(书记官)', layer: '势力', directed: true, start: 2, evidence: '顾青螺的腰牌上刻着港务司的锚纹。', chapterRef: '第 2 章 · 第 10 段' },
  { id: 'e6', from: 'wei', to: 'jin', label: '首领', layer: '势力', directed: true, start: 5, evidence: '“烬门上下,只听魏烬一人。”', chapterRef: '第 5 章 · 第 2 段' },
  { id: 'e7', from: 'lu', to: 'jin', label: '暗中效力', layer: '势力', directed: true, start: 13, cond: '仅限知情者可见', evidence: '陆遥在潮汐台旧码头收下烬门的黑铁令牌。', chapterRef: '第 13 章 · 第 8 段', known: { author: 13, reader: 16, shen: 18 } },
  { id: 'e8', from: 'jin', to: 'chao', label: '据点', layer: '背景', directed: true, start: 8, evidence: '潮汐台塔楼夜里亮着不属于港务司的灯。', chapterRef: '第 8 章 · 第 3 段' },
  { id: 'e9', from: 'shen', to: 'ning', label: '精通', layer: '背景', directed: true, start: 1, evidence: '沈砚自幼修习凝潮术。', chapterRef: '第 1 章 · 第 2 段' },
  { id: 'e10', from: 'shen', to: 'ting', label: '习得(第 9 章)', layer: '背景', directed: true, start: 9, evidence: '师父的残谱末页,写着“听火”二字。', chapterRef: '第 9 章 · 第 3 段' },
  { id: 'e11', from: 'ning', to: 'lie', label: '雨中克制', layer: '技能克制', directed: true, start: 4, cond: '仅限雨天;晴天与未知天气不判定', evidence: '“水生潮,潮灭火。雨夜里,烈焰刀势近不了凝潮三尺。”', chapterRef: '第 4 章 · 第 6 段' },
  { id: 'e12', from: 'wei', to: 'lie', label: '掌握', layer: '背景', directed: true, start: 5, evidence: '魏烬的窄刀上缠着一线赤光。', chapterRef: '第 5 章 · 第 11 段' },
]

export const CHARACTERS = [
  { id: 'shen', name: '沈砚', alias: ['砚哥', '守夜人'], role: '主角', faction: '港务司', first: 1, identity: '港务司守夜人,凝潮术传人', look: '身形清瘦,右手指节常年泛白', trait: '克制、多疑、重承诺', goal: '护住雾港,查清师门旧案', bottom: '不伤无辜,不弃同伴', voice: '短句,少用感叹', quote: '“雨不是敌人,是还没被借走的力气。”', confirmed: true },
  { id: 'lu', name: '陆遥', alias: ['遥子'], role: '重要配角', faction: '港务司 / 烬门(暗)', first: 1, identity: '沈砚同门,医者出身', look: '眉目温和,左耳有一道旧疤', trait: '细致、犹疑、重情', goal: '救下病重的妹妹', bottom: '(未确认)', voice: '语速慢,常带笑', quote: '“这世上没有救不回来的人,只有来得太迟的人。”', confirmed: false },
  { id: 'gu', name: '顾青螺', alias: ['顾书记'], role: '重要配角', faction: '港务司', first: 2, identity: '港务司书记官', look: '惯穿青灰长衫,腕上缠着墨线', trait: '精明、爱算账', goal: '查清港务司十年前的亏空', bottom: '账目不可涂改', voice: '条理分明,爱用数字', quote: '“账是不会骗人的,骗人的是记账的人。”', confirmed: true },
  { id: 'wei', name: '魏烬', alias: ['烬主'], role: '反派', faction: '烬门', first: 5, identity: '烬门首领', look: '蓑衣窄刀,不带灯', trait: '冷静、傲慢、有原则', goal: '夺回被港务司收走的烬门旧地', bottom: '不杀妇孺', voice: '平缓,字字清楚', quote: '“火不会因雨而灭,只会换个地方烧。”', confirmed: true },
]

export const ABILITIES: Record<string, { name: string; learned: number; mastery: string }[]> = {
  shen: [{ name: '凝潮术', learned: 1, mastery: '精通' }, { name: '听火诀', learned: 9, mastery: '入门' }],
  lu: [{ name: '针灸术', learned: 1, mastery: '精通' }, { name: '烬门秘令', learned: 13, mastery: '了解' }],
  gu: [{ name: '算盘速记', learned: 2, mastery: '精通' }],
  wei: [{ name: '烈焰刀势', learned: 5, mastery: '大成' }],
}

export const GROWTH: Record<string, Record<number, { realm: string; motive: string; injury: string; belief: string }>> = {
  shen: {
    5: { realm: '凝潮·中阶', motive: '守住港务司的差事', injury: '无', belief: '规矩即是庇护' },
    9: { realm: '凝潮·中阶 / 听火·入门', motive: '查清师门旧案', injury: '左肩旧伤', belief: '规矩之外也要有人守夜' },
    12: { realm: '凝潮·高阶', motive: '护住雾港,等待陆遥', injury: '右手指节寒伤', belief: '承诺高于胜负' },
  },
  lu: {
    5: { realm: '医者', motive: '照顾病妹', injury: '无', belief: '救人不问立场' },
    9: { realm: '医者', motive: '凑够妹妹的药费', injury: '无', belief: '救人不问立场' },
    12: { realm: '医者', motive: '(第 13 章后揭示)', injury: '无', belief: '救人不问立场' },
  },
}

export const HISTORY = [
  { id: 'h1', story: '十二年前', title: '烬门旧地被收归港务司', place: '潮汐台', who: '魏烬、港务司前司长', chapter: 5, order: 1 },
  { id: 'h2', story: '十年前', title: '港务司账目出现亏空', place: '港务司', who: '顾青螺之父', chapter: 15, order: 2 },
  { id: 'h3', story: '八年前', title: '沈砚师门覆灭', place: '雾港外海', who: '沈砚之师、烬门', chapter: 9, order: 3 },
  { id: 'h4', story: '三年前', title: '沈砚受聘为守夜人', place: '港务司', who: '沈砚', chapter: 1, order: 4 },
  { id: 'h5', story: '(年代未知)', title: '潮汐台灯塔建成', place: '潮汐台', who: '(未知)', chapter: 8, order: 5 },
]

export const PLACES = [
  { id: 'p1', name: '雾港', type: '城市', parent: '—', x: 50, y: 52 },
  { id: 'p2', name: '北门', type: '城门', parent: '雾港', x: 34, y: 28 },
  { id: 'p3', name: '潮汐台', type: '据点', parent: '雾港', x: 76, y: 64 },
  { id: 'p4', name: '港务司', type: '官署', parent: '雾港', x: 48, y: 46 },
  { id: 'p5', name: '栈桥', type: '码头', parent: '雾港', x: 24, y: 70 },
]

export const SETTINGS_CARDS = [
  { id: 's1', name: '雾港', cat: '地点', status: '已确认', summary: '潮汐与雾锁住的港城,分北门、栈桥、潮汐台三处要地。', drawer: false },
  { id: 's2', name: '港务司', cat: '宗门与组织', status: '已确认', summary: '统辖港口秩序,设司长、书记官、守夜人三级。', drawer: true },
  { id: 's3', name: '烬门', cat: '宗门与组织', status: '已确认', summary: '旧地被收归后转入暗处,以火系刀势闻名。', drawer: true },
  { id: 's4', name: '禁火令', cat: '规则', status: '草案', summary: '第 13 章起,雾港夜间禁止明火(旧规则:第 12 章前只禁码头)。', drawer: false },
  { id: 's5', name: '旧例·夜巡制', cat: '规则', status: '废止', summary: '第 8 章起由守夜人制取代。', drawer: false },
]

export const POWER_TREE = [
  { realm: '凝潮', stages: ['初阶', '中阶', '高阶'], cost: '耗气血;雨中消耗减半', env: '水汽充足时增强', counter: '克制火系招式(仅限雨天)' },
  { realm: '听火', stages: ['入门', '小成', '大成'], cost: '耗听觉,过度使用致短暂失聪', env: '雨中失效', counter: '被凝潮压制(条件待补充)' },
  { realm: '烈焰刀势', stages: ['一重', '二重', '大成'], cost: '耗心火,伤及自身', env: '干燥时增强', counter: '雨夜被凝潮术克制' },
]

export const FORESHADOWS = [
  { id: 'fs1', title: '师父坟前的半旧信物', plant: 11, expect: 14, who: '沈砚', status: '未回收', evidence: '第 11 章 · 第 7 段', note: '第 12 章出现信物,尚未交代来历' },
  { id: 'fs2', title: '烬门黑铁令牌', plant: 8, expect: 13, who: '陆遥', status: '推进中', evidence: '第 8 章 · 第 11 段', note: '第 13 章陆遥收下令牌' },
  { id: 'fs3', title: '潮汐台塔楼的异色灯', plant: 8, expect: 10, who: '—', status: '逾期', evidence: '第 8 章 · 第 3 段', note: '预期第 10 章回收,尚未交代' },
  { id: 'fs4', title: '顾青螺腕上的墨线', plant: 2, expect: null, who: '顾青螺', status: '未设期限', evidence: '第 2 章 · 第 10 段', note: '' },
  { id: 'fs5', title: '沈砚右手寒伤', plant: 6, expect: 9, who: '沈砚', status: '已回收', evidence: '第 9 章 · 第 1 段', note: '听火诀残谱载有疗法' },
]

export const CONSISTENCY = [
  { id: 'k1', kind: '路程', level: '确认冲突', title: '北门至潮汐台耗时冲突', a: '第 3 章:北门至潮汐台步行单程两刻钟', b: '第 12 章:“一刻钟内往返”', chapters: '第 3 章 / 第 12 章' },
  { id: 'k2', kind: '技能', level: '待证实', title: '听火诀雨中使用', a: '第 12 章:魏烬称听火诀雨中无效', b: '第 9 章:习得听火诀时未提及环境限制', chapters: '第 9 章 / 第 12 章' },
  { id: 'k3', kind: '动机', level: '待证实', title: '陆遥迟迟未出现', a: '第 11 章:陆遥承诺子时到北门', b: '第 12 章:子时仍未现身(无解释)', chapters: '第 11 章 / 第 12 章' },
]

export const LIB_BOOKS = [
  { id: 'lb1', title: '群仙谱', author: '青灯客', genre: '仙侠群像', lang: '中文', status: '完结', source: '本地书单', auth: 'full', year: '2019', intro: '十二位修士在九州乱世中的群像叙事,擅长多线收束。' },
  { id: 'lb2', title: '九州行', author: '白鹭洲', genre: '仙侠群像', lang: '中文', status: '连载', source: 'Open Library', auth: 'meta', year: '2023', intro: '一场跨越九州的长途护送。(仅书目,无全文)' },
  { id: 'lb3', title: 'The Salt Tide', author: 'M. Hale', genre: '奇幻', lang: '英文', status: '完结', source: 'Google Books', auth: 'meta', year: '2017', intro: '港城奇幻,潮汐与家族诅咒。(仅书目)' },
  { id: 'lb4', title: '山海异闻录', author: '墨小七', genre: '志怪', lang: '中文', status: '完结', source: '本地书单', auth: 'full', year: '2021', intro: '短篇志怪合集。' },
]

export const CARDS = [
  { id: 'c1', title: '群像战斗的节奏切换', type: '节奏', book: '群仙谱', evidence: '第 31 章 · 战斗段落', tags: ['群像', '战斗'], use: '仅供本书构思参考', valid: true },
  { id: 'c2', title: '伏笔与回收的间隔', type: '伏笔', book: '群仙谱', evidence: '第 12 / 58 章', tags: ['伏笔'], use: '仅供本书构思参考', valid: true },
  { id: 'c3', title: '双视角冲突升级', type: '视角', book: '山海异闻录', evidence: '第 4 篇', tags: ['视角', '冲突'], use: '授权已到期,不可发送', valid: false },
]

export const SUMMARIES = [
  { no: 9, title: '听火', text: '沈砚在师父遗物中找到残谱,习得听火诀。陆遥为他诊治旧伤,二人在谱前许下同赴北门的约定。', events: ['沈砚习得听火诀', '陆遥诊治沈砚旧伤'], rev: 'r9 · 已定稿', updated: '2026-12-02' },
  { no: 10, title: '夜航', text: '顾青螺在港务司账册中发现十年前的亏空,请沈砚夜渡内港。途中遭遇烬门斥候。', events: ['发现亏空线索', '遭遇烬门斥候'], rev: 'r6 · 已定稿', updated: '2026-12-09' },
  { no: 11, title: '誓言', text: '沈砚在师父坟前立誓护住雾港,留下半旧信物。陆遥约定子时在北门汇合。', events: ['坟前立誓', '陆遥约定子时到北门'], rev: 'r8 · 已定稿', updated: '2026-12-15' },
]

export const MODELS_CONFIG = [
  { task: '构思与推演', model: 'Claude Sonnet', cap: '长上下文 · 流式', cap_ok: true, limit: '8K 输出' },
  { task: '正文生成', model: 'Claude Sonnet', cap: '流式 · 结构化', cap_ok: true, limit: '4K 输出' },
  { task: '一致性核对', model: 'galaxy-chat-72b', cap: '流式', cap_ok: false, limit: '4K 输出' },
  { task: '事实提取', model: 'galaxy-chat-72b', cap: '流式', cap_ok: false, limit: '2K 输出' },
]

export const COST_ROWS = [
  { date: '12-26', book: '雾港', provider: 'Claude', task: '正文生成', tokens: 18200, cost: 2.18, cur: 'CNY' },
  { date: '12-26', book: '雾港', provider: 'Claude', task: '构思与推演', tokens: 9400, cost: 1.13, cur: 'CNY' },
  { date: '12-25', book: '雾港', provider: '星河网关', task: '一致性核对', tokens: 31000, cost: null, cur: 'CNY' },
  { date: '12-24', book: '灯下客', provider: 'Claude', task: '正文生成', tokens: 22600, cost: 2.71, cur: 'CNY' },
  { date: '12-23', book: '雾港', provider: 'OpenAI', task: '构思与推演', tokens: 7100, cost: 0.31, cur: 'USD' },
]

export const SESSIONS = [
  { id: 's1', title: '第 12 章雨战构思', when: '今天', book: '雾港' },
  { id: 's2', title: '烬门首领的动机', when: '昨天', book: '雾港' },
  { id: 's3', title: '陆遥的出场方式', when: '12-22', book: '雾港' },
]
