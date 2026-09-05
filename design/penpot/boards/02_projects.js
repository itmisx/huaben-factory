const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('02 · 项目列表'); if(old) old.remove();
const p=storage.pos(1,0);
const b=storage.board('02 · 项目列表',p.x,p.y,1280,840);
storage.shell(b,{nav:'projects',crumb:['项目'],hoverProject:'企业内训'});
B(b,1136,11,112,'新建项目','primary');

X(b,264,88,'项目',{size:22,w:600});
X(b,264,122,'一个项目就是一部剧集，其下容纳若干故事，每个故事产出一条成片',{size:13,c:T.fg3});

// 层级示意条
R(b,264,152,984,64,{fill:T.surface,stroke:T.line,r:10,name:'层级示意'});
const hier=[[288,'项目','剧集 · 绑定本地工作目录'],[520,'故事','一条视频的完整流水线'],[752,'成片','MP4 + 分镜 + 音频 + 字幕']];
hier.forEach(function(h,i){
  R(b,h[0],170,18,18,{fill:i===0?T.accent:T.cardHi,stroke:i===0?null:T.lineHi,r:5});
  X(b,h[0]+5,173,String(i+1),{size:11,c:i===0?'#FFFFFF':T.fg3,w:600});
  X(b,h[0]+28,168,h[1],{size:13,w:500});
  X(b,h[0]+28,188,h[2],{size:11,c:T.fg3});
  if(i<2) X(b,h[0]+196,174,'›',{size:16,c:T.fg3});
});
X(b,1000,168,'层级固定为两级',{size:11,c:T.fg3});
X(b,1000,188,'项目不产出视频，故事才产出',{size:11,c:T.fg3});

const data=[
 ['科普系列','面向中学生的科学常识短片','故事 6','成片 1','~/Movies/话本/科普系列','09-04 11:12','ok','连载中'],
 ['企业内训','入职流程与安全规范','故事 3','成片 3','~/Movies/话本/内训','09-02 17:40','mute','已完结'],
 ['儿童故事','睡前童话，双角色对白','故事 12','成片 9','~/Movies/话本/童话','08-29 09:05','ok','连载中'],
 ['产品说明','功能讲解与上手引导','故事 2','成片 0','~/Movies/话本/产品','08-27 22:31','mute','筹备中'],
 ['历史杂谈','冷知识与人物小传','故事 5','成片 4','~/Documents/话本/历史','08-21 15:08','mute','已完结']
];
data.forEach(function(d,i){
  const cx=264+(i%3)*336, cy=240+Math.floor(i/3)*192;
  R(b,cx,cy,312,168,{fill:T.card,stroke:T.line,r:12,name:'项目卡 · '+d[0]});
  X(b,cx+20,cy+18,d[0],{size:16,w:500});
  X(b,cx+276,cy+16,'···',{size:14,c:T.fg3,name:'操作菜单入口'});
  X(b,cx+20,cy+44,d[1],{size:12,c:T.fg2});
  BD(b,cx+20,cy+70,d[7],d[6]);
  X(b,cx+20,cy+106,d[2],{size:12,c:T.fg2,mono:true});
  X(b,cx+96,cy+106,d[3],{size:12,c:T.fg2,mono:true});
  X(b,cx+20,cy+126,d[4],{size:11,c:T.fg3,mono:true});
  R(b,cx+20,cy+148,272,1,{fill:T.line});
  X(b,cx+20,cy+154,'更新于 '+d[5],{size:11,c:T.fg3,mono:true});
});
// 新建入口
const nx=264+(5%3)*336, ny=240+192;
R(b,nx,ny,312,168,{stroke:T.lineHi,r:12,name:'新建项目入口'});
X(b,nx+134,ny+62,'+',{size:26,c:T.fg3});
X(b,nx+112,ny+102,'新建项目',{size:13,c:T.fg2});

// 展开的操作菜单（第二张卡）
const mx=264+336+180, my=240+38;
R(b,mx,my,168,124,{fill:T.cardHi,stroke:T.lineHi,r:10,name:'项目操作菜单'});
const menu=[['编辑项目',T.fg],['在访达中显示',T.fg],['复制工作目录',T.fg],['删除项目',T.err]];
menu.forEach(function(m,i){
  if(i===3) R(b,mx+10,my+88,148,1,{fill:T.line});
  X(b,mx+14,my+12+i*28,m[0],{size:12,c:m[1]});
});
return 'ok';
