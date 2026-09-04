const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('07 · 工作台 ① 剧本分镜'); if(old) old.remove();
const p=storage.pos(1,0);
const b=storage.board('07 · 工作台 ① 剧本分镜',p.x,p.y,1280,840);
storage.wb(b,1,{status:'分镜就绪',statusKind:'ok',maxReady:3,lockHint:'④⑤ 需画面与语音均完成',
  stepState:{kind:'ok',text:'已完成',detail:'12 格 · 21 句 · 目标 60 秒 · 尚未出图'}});

// ══ 第一行：角色表（整行，横向排布，形象描述完整可见）══
R(b,264,132,984,104,{fill:T.card,stroke:T.line,r:12,name:'角色表'});
X(b,284,150,'角色表',{size:13,w:500});
X(b,344,152,'编剧依命题生成',{size:10,c:T.fg3});
X(b,436,152,'改形象将同步各格提示词，需重新出图',{size:10,c:T.warn});
X(b,1166,151,'+ 添加角色',{size:11,c:T.fg2});
[['旁白','不出镜，仅承担解说',0],
 ['小太阳','微笑的太阳，戴墨镜，白板简笔画风',1],
 ['小叶子','卷边的叶片，圆眼睛，细线条',1]].forEach(function(c,i){
  const cx=284+i*320;
  R(b,cx,172,304,44,{fill:T.input,stroke:T.line,r:8,name:'角色 · '+c[0]});
  X(b,cx+14,183,c[0],{size:13});
  X(b,cx+80,185,c[1],{size:10,c:T.fg3});
  X(b,cx+278,182,c[2]?'···':'—',{size:12,c:T.fg3});
});

// ══ 第二行：分镜（清单 + 编辑，同级兄弟，顶边对齐）══
const E=252;
// 左：分镜清单
R(b,264,E,300,496,{fill:T.card,stroke:T.line,r:12,name:'分镜清单'});
X(b,284,E+18,'分镜清单',{size:13,w:500});
X(b,284,E+40,'共 12 格 · 目标 60 秒',{size:11,c:T.fg3});
R(b,284,E+62,260,1,{fill:T.line});
[['p01','开篇设问',2],['p02','认识叶片',2],['p03','阳光登场',3],['p04','水与养分',2],
 ['p05','光合反应',2],['p06','产出氧气',2],['p07','能量去向',1]].forEach(function(d,i){
  const y=E+74+i*58, on=i===2;
  if(on){R(b,276,y,276,50,{fill:T.cardHi,r:8});R(b,276,y+13,3,24,{fill:T.accent,r:2});}
  X(b,292,y+9,d[0],{size:11,c:on?T.accent:T.fg3,mono:true});
  X(b,292,y+26,d[1],{size:13,c:on?T.fg:T.fg2,w:on?500:400});
  X(b,516,y+26,d[2]+' 句',{size:11,c:T.fg3});
});
R(b,284,E+466,260,1,{fill:T.line});
X(b,284,E+474,'显示 p01–p07 · 向下滚动查看其余 5 格',{size:10,c:T.fg3});

// 右：分镜编辑
R(b,588,E,660,496,{fill:T.card,stroke:T.line,r:12,name:'分镜编辑'});
X(b,612,E+18,'p03 · 阳光登场',{size:15,w:500});
B(b,1128,E+12,96,'重新编剧','ghost');
R(b,612,E+50,612,1,{fill:T.line});

X(b,612,E+66,'画面描述',{size:12,c:T.fg2,w:500});
R(b,612,E+86,612,56,{fill:T.input,stroke:T.line,r:7});
X(b,624,E+96,'小太阳从画面右上探头，光线以放射短线指向叶片；孩子仰头张望，',{size:13});
X(b,624,E+118,'背景留白，构图偏左，无任何文字。',{size:13});

X(b,612,E+156,'绘图提示词',{size:12,c:T.fg2,w:500});
X(b,1104,E+156,'风格锚点已锁定',{size:11,c:T.fg3});
R(b,612,E+176,612,66,{fill:T.input,stroke:T.line,r:7});
X(b,624,E+186,'whiteboard doodle comic strip, black ink hand-drawn',{size:11,c:T.fg2,mono:true});
X(b,624,E+204,'sketch on plain white background, smiling sun peeking,',{size:11,c:T.fg2,mono:true});
X(b,624,E+222,'no text, no words, no letters, no watermark',{size:11,c:T.accent,mono:true});

storage.field(b,612,E+250,180,'随机种子','84213','');
storage.field(b,816,E+250,180,'画幅','16 : 9','');
storage.field(b,1020,E+250,204,'预计时长','6.2 秒','');

X(b,612,E+330,'台词',{size:12,c:T.fg2,w:500});
X(b,1160,E+330,'+ 添加台词',{size:12,c:T.fg3});
[['旁白','narrator','那么，能量究竟从何而来？'],
 ['小太阳','sun','当然是我啦！'],
 ['旁白','narrator','阳光落在叶片上，故事就此开始。']].forEach(function(l,i){
  const y=E+350+i*48;
  R(b,612,y,612,42,{fill:T.input,stroke:T.line,r:7});
  BD(b,624,y+10,l[0],l[1]==='narrator'?'mute':'accent');
  X(b,712,y+12,l[2],{size:13});
  X(b,1188,y+12,'···',{size:13,c:T.fg3});
});

B(b,1020,790,100,'放弃修改','ghost');
B(b,1132,790,116,'保存','default');
return b.id;
