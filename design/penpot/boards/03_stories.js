const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('03 · 故事列表'); if(old) old.remove();
const p=storage.pos(0,1);
const b=storage.board('03 · 故事列表',p.x,p.y,1280,840);
// hoverProject / hoverStory：把悬停态画出来，否则「⋯ 与 + 只在悬停时出现」
// 这条交互在设计稿上不可见，实现时容易漏掉
storage.shell(b,{nav:'projects',crumb:['项目','科普系列'],project:'科普系列',
                 hoverStory:'为什么天是蓝的'});
B(b,1136,11,112,'新建故事','primary');

// 剧集信息头
R(b,264,84,984,92,{fill:T.card,stroke:T.line,r:12,name:'剧集信息'});
R(b,286,106,48,48,{fill:T.accentBg,stroke:T.accentLine,r:10});
X(b,301,120,'剧',{size:17,w:600,c:T.accent});
X(b,350,102,'科普系列',{size:19,w:600});
BD(b,438,103,'连载中','ok');
X(b,350,130,'面向中学生的科学常识短片',{size:12,c:T.fg2});
X(b,350,150,'~/Movies/话本/科普系列',{size:11,c:T.fg3,mono:true});
X(b,556,150,'在访达中显示',{size:11,c:T.fg2});
const stat=[[920,'故事','6'],[1010,'已成片','1'],[1100,'运行中','1'],[1180,'待修复','1']];
stat.forEach(function(s){
  X(b,s[0],106,s[1],{size:11,c:T.fg3});
  X(b,s[0],124,s[2],{size:15,w:600,mono:true});
});
X(b,1218,98,'···',{size:14,c:T.fg3,name:'剧集操作菜单入口'});

// 表头
R(b,264,196,984,34,{fill:T.surface,r:8});
[[284,'故事标题'],[620,'状态'],[760,'目标时长'],[880,'分镜'],[990,'台词'],[1100,'更新时间']]
  .forEach(c=>X(b,c[0],205,c[1],{size:11,c:T.fg3,w:600,ls:.8}));

const rows=[
 ['光合作用是什么','第 1 话','已完成','ok','60 秒','12 格','21 句','09-04 11:12'],
 ['为什么天是蓝的','第 2 话','合成中','run','60 秒','11 格','19 句','09-04 10:38'],
 ['潮汐从何而来','第 3 话','部分完成','warn','90 秒','16 格','28 句','09-03 19:22'],
 ['地震的成因','第 4 话','分镜就绪','mute','60 秒','12 格','20 句','09-03 14:05'],
 ['疫苗如何生效','第 5 话','失败','err','60 秒','12 格','22 句','09-02 21:47'],
 ['黑洞的边界','第 6 话','草稿','mute','30 秒','—','—','09-01 08:12']
];
rows.forEach(function(r,i){
  const y=238+i*60;
  R(b,264,y,984,52,{fill:T.card,stroke:T.line,r:10,name:'故事行 · '+r[0]});
  X(b,284,y+9,r[1],{size:10,c:T.fg3,mono:true});
  X(b,284,y+25,r[0],{size:14,w:500});
  BD(b,620,y+15,r[2],r[3]);
  X(b,760,y+18,r[4],{size:12,c:T.fg2,mono:true});
  X(b,880,y+18,r[5],{size:12,c:T.fg2,mono:true});
  X(b,990,y+18,r[6],{size:12,c:T.fg2,mono:true});
  X(b,1100,y+18,r[7],{size:12,c:T.fg3,mono:true});
  X(b,1216,y+16,'···',{size:14,c:T.fg3});
});
// 行操作菜单（第一行展开）
const mx=1088, my=272;
R(b,mx,my,152,152,{fill:T.cardHi,stroke:T.lineHi,r:10,name:'故事操作菜单'});
[['打开工作台',T.fg],['编辑基本信息',T.fg],['克隆为新故事',T.fg],['在访达中显示',T.fg],['删除故事',T.err]]
 .forEach(function(m,i){
   if(i===4) R(b,mx+10,my+116,132,1,{fill:T.line});
   X(b,mx+14,my+12+i*28,m[0],{size:12,c:m[1]});
 });
X(b,264,610,'共 6 话 · 已完成 1 · 运行中 1 · 待修复 1 · 失败 1 · 草稿 1',{size:12,c:T.fg3});
X(b,264,632,'「运行中」仅指有阶段正在执行的故事；「部分完成」为终态，计入待修复',{size:11,c:T.fg3});
return 'ok';
