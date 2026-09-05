const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
const old=storage.findBoard('12 · 弹层与运行态规范'); if(old) old.remove();
const p=storage.pos(0,2);
const b=storage.board('12 · 弹层与运行态规范',p.x,p.y,1280,840);
X(b,56,44,'弹层与运行态规范',{size:22,w:600});
X(b,56,78,'工作台内的临时界面与状态约束；弹层宽度统一 368，页脚按钮右对齐',{size:12,c:T.fg3});

// ── ① 重绘弹层 ──
R(b,56,110,368,330,{fill:T.card,stroke:T.lineHi,r:12,name:'弹层 · 重绘'});
X(b,76,132,'重绘 p03',{size:16,w:600});
X(b,76,158,'阳光登场 · 当前 seed 84213',{size:11,c:T.fg3,mono:true});
R(b,76,182,328,1,{fill:T.line});
X(b,76,196,'绘图提示词',{size:12,c:T.fg2,w:500});
R(b,76,218,328,64,{fill:T.input,stroke:T.line,r:7});
X(b,88,230,'whiteboard doodle comic strip, black',{size:10,c:T.fg2,mono:true});
X(b,88,246,'ink, smiling sun peeking, no text',{size:10,c:T.fg2,mono:true});
X(b,88,262,'…',{size:10,c:T.fg3,mono:true});
X(b,76,294,'随机种子',{size:12,c:T.fg2,w:500});
R(b,76,316,208,34,{fill:T.input,stroke:T.line,r:7});
X(b,88,325,'84213',{size:12,mono:true});
B(b,294,316,110,'随机一个','default');
R(b,76,364,12,12,{fill:T.accent,r:6});
X(b,96,363,'仅本次生效',{size:12});
R(b,206,364,12,12,{stroke:T.lineHi,r:6});
X(b,226,363,'写回故事板',{size:12,c:T.fg2});
R(b,76,392,328,1,{fill:T.line});
B(b,232,402,80,'取消','ghost');
B(b,324,402,80,'重绘','primary');

// ── ② 改写提示词弹层 ──
R(b,456,110,368,330,{fill:T.card,stroke:T.errLine,r:12,name:'弹层 · 改写提示词'});
X(b,476,132,'改写提示词 p08',{size:16,w:600});
X(b,476,158,'夜间呼吸 · 内容审核未通过',{size:11,c:T.err});
R(b,476,182,328,52,{fill:T.errBg,stroke:T.errLine,r:7});
X(b,490,194,'服务端返回：提示词包含疑似敏感表述',{size:11,c:T.fg2});
X(b,490,212,'原样重试必然再次失败，需改写后再提交',{size:11,c:T.fg3});
X(b,476,246,'绘图提示词',{size:12,c:T.fg2,w:500});
R(b,476,268,328,88,{fill:T.input,stroke:T.line,r:7});
X(b,488,280,'whiteboard doodle, a leaf breathing at',{size:10,c:T.fg2,mono:true});
X(b,488,296,'night, ',{size:10,c:T.fg2,mono:true});
X(b,534,296,'dark suffocating atmosphere',{size:10,c:T.err,mono:true});
X(b,488,312,'no text, no words, no letters',{size:10,c:T.fg2,mono:true});
X(b,488,334,'标红片段为服务端指出的疑似问题',{size:10,c:T.fg3});
R(b,476,372,328,1,{fill:T.line});
B(b,608,382,80,'取消','ghost');
B(b,700,382,104,'保存并重绘','primary');

// ── ③ 批量选择态 ──
R(b,856,110,368,330,{fill:T.card,stroke:T.line,r:12,name:'态 · 批量选择'});
X(b,876,132,'批量选择',{size:16,w:600});
X(b,876,158,'点「批量重绘」进入多选，卡片左上出现勾选框',{size:11,c:T.fg3});
R(b,876,182,328,44,{fill:T.cardHi,stroke:T.lineHi,r:8});
X(b,890,196,'已选 3 格',{size:12,w:500});
X(b,964,196,'全选失败格',{size:11,c:T.fg2});
X(b,1048,196,'重绘所选',{size:11,c:T.accent});
X(b,1130,196,'退出多选',{size:11,c:T.fg3});
[[876,'p05',1],[1006,'p08',1],[876,'p10',0],[1006,'p11',0]].forEach(function(c,i){
  const cx=c[0], cy=242+Math.floor(i/2)*92;
  R(b,cx,cy,152,80,{fill:T.input,stroke:c[2]?T.accentLine:T.line,r:8});
  R(b,cx+10,cy+10,16,16,{fill:c[2]?T.accent:null,stroke:c[2]?null:T.lineHi,r:4});
  if(c[2]) X(b,cx+14,cy+11,'✓',{size:11,c:'#FFFFFF'});
  X(b,cx+36,cy+12,c[1],{size:11,c:T.fg3,mono:true});
  X(b,cx+36,cy+52,c[2]?'已选':'未选',{size:11,c:c[2]?T.accent:T.fg3});
});

// ── ④ partial 继续确认 ──
R(b,56,470,368,200,{fill:T.card,stroke:T.warnLine,r:12,name:'确认 · 带缺口继续'});
X(b,76,492,'仍有 3 格未出图',{size:15,w:600});
R(b,76,522,328,60,{fill:T.warnBg,stroke:T.warnLine,r:7});
X(b,90,534,'1 格审核失败、2 格待出图。继续将以占位',{size:11,c:T.fg2});
X(b,90,552,'画面参与合成，成片会有空白分镜。',{size:11,c:T.fg2});
X(b,76,594,'故事将标记为「部分完成」，可修复后重跑',{size:11,c:T.fg3});
B(b,216,620,80,'返回修复','ghost');
B(b,308,620,96,'仍要继续','default');

// ── ⑤ 运行中锁定 ──
R(b,456,470,368,200,{fill:T.card,stroke:T.runLine,r:12,name:'态 · 运行中锁定'});
X(b,476,492,'运行中，编辑已锁定',{size:15,w:600});
R(b,476,522,328,60,{fill:T.runBg,stroke:T.runLine,r:7});
X(b,490,534,'画面生成进行中，故事板与基本信息置为只读，',{size:11,c:T.fg2});
X(b,490,552,'避免产物与故事板不一致。',{size:11,c:T.fg2});
X(b,476,594,'点顶栏「终止」后解锁；已完成的分镜不受影响',{size:11,c:T.fg3});
B(b,700,620,104,'终止运行','ghost');

// ── ⑥ 交互规则 ──
X(b,856,470,'其余交互约定',{size:13,w:500});
R(b,856,494,368,1,{fill:T.line});
const rules=[
 ['侧栏点故事','进入该故事当前状态对应的步骤；若手动切换过，以上次停留的步骤优先'],
 ['列表滚动','运行中当前处理项自动滚入视野；用户手动滚动后暂停自动跟随'],
 ['长列表','侧栏树 / 分镜清单 / 台词清单均可滚动，底部注明可见范围与总数'],
 ['多选退出','执行重绘后自动退出多选；Esc 亦可退出'],
 ['弹层关闭','Esc 关闭，点遮罩不关闭（避免误触丢失已改的提示词）'],
 ['行内「⋯」菜单','悬停出现，点击展开；展开期间该行的操作按钮钉住不随 hover 消失'],
 ['行内菜单关闭','Esc 或点击菜单与触发按钮**之外**的区域；菜单自身的点击不算外部']
];
rules.forEach(function(r,i){
  const y=512+i*38;
  X(b,856,y,r[0],{size:12,c:T.fg2,w:500});
  X(b,856,y+18,r[1],{size:11,c:T.fg3});
  if(i<rules.length-1) R(b,856,y+30,368,1,{fill:T.line});
});
return 'ok';
