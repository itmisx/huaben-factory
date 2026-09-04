const T=storage.T, R=storage.rect, X=storage.txt, B=storage.btn, BD=storage.badge, F=storage.field;
const old = storage.findBoard('00 · 设计系统'); if(old) old.remove();
const p = storage.pos(0,0);
const b = storage.board('00 · 设计系统', p.x, p.y, 1280, 840);

X(b, 56, 48, '话本工厂 · 设计系统', {size:26, w:600, c:T.fg});
X(b, 56, 84, 'Design System · 暗色基调 / 单一强调色 / 层级靠面与留白建立', {size:13, c:T.fg3});
R(b, 56, 116, 1168, 1, {fill:T.line});

// ---- 色板 ----
let y = storage.sec(b, 56, 144, '色彩');
const swat = [
  ['bg 基底', T.bg], ['surface 底面', T.surface], ['card 卡片', T.card], ['cardHi 悬浮', T.cardHi],
  ['line 分隔', T.line], ['lineHi 描边', T.lineHi], ['fg 主文', T.fg], ['fg2 次文', T.fg2],
  ['fg3 弱文', T.fg3], ['accent 强调', T.accent], ['ok 成功', T.ok], ['run 进行', T.run],
  ['warn 警示', T.warn], ['err 失败', T.err]
];
swat.forEach((s,i)=>{
  const cx = 56 + (i%7)*168, cy = y + Math.floor(i/7)*88;
  R(b, cx, cy, 148, 44, {fill:s[1], stroke:T.line, r:8});
  X(b, cx, cy+52, s[0], {size:12, c:T.fg2});
  X(b, cx, cy+68, s[1], {size:11, c:T.fg3, mono:true});
});

// ---- 字阶 ----
y = storage.sec(b, 56, 348, '字阶 · Noto Sans SC / JetBrains Mono');
const type = [
  ['标题 26 / 600', 26, 600, T.fg],
  ['小节 20 / 600', 20, 600, T.fg],
  ['分区 16 / 500', 16, 500, T.fg],
  ['正文 14 / 400', 14, 400, T.fg],
  ['辅助 13 / 400', 13, 400, T.fg2],
  ['注记 12 / 400', 12, 400, T.fg3]
];
let ty = y;
type.forEach(t=>{ X(b, 56, ty, t[0], {size:t[1], w:t[2], c:t[3]}); ty += t[1] + 16; });
X(b, 400, y, 'p03 · seed 84213 · 00:12.480', {size:13, c:T.fg2, mono:true});
X(b, 400, y+26, '等宽用于标识、时长、路径与费用', {size:12, c:T.fg3});

// ---- 组件 ----
y = storage.sec(b, 400, 348+84, '控件');
B(b, 400, y, 104, '启动全流程', 'primary');
B(b, 516, y, 92, '运行至此', 'default');
B(b, 620, y, 68, '终止', 'ghost');
let bx = 400; const by = y + 50;
[['已完成','ok'],['生成中','run'],['待重算','warn'],['失败','err'],['草稿','mute']].forEach(s=>{
  bx += BD(b, bx, by, s[0], s[1]).w + 8;
});
F(b, 400, by + 42, 260, '目标时长', '60 秒', '');
F(b, 680, by + 42, 260, 'API 凭据', '', 'sk-··········');

// ---- 卡片样例 ----
y = 348 + 68;
const cy = y;
R(b, 976, cy, 248, 132, {fill:T.card, stroke:T.line, r:12, name:'card:sample'});
X(b, 996, cy+18, '光合作用', {size:16, w:500});
BD(b, 996, cy+46, '画面就绪', 'ok');
X(b, 996, cy+80, '12 格 · 60 秒', {size:12, c:T.fg2});
X(b, 996, cy+100, '~/Movies/科普系列', {size:11, c:T.fg3, mono:true});

// ---- 尺度 ----
y = storage.sec(b, 56, 700, '间距 4 / 8 / 12 / 16 / 24 / 32 / 48    圆角 5 控件 · 7 按钮 · 12 卡片');
X(b, 56, 724, '页面 1280×840 · 侧栏 232 · 顶栏 56 · 内容左右留白 32', {size:12, c:T.fg3});
return penpotUtils.shapeStructure(b, 1).id;
