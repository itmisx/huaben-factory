const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
let old,p,b;
// ===== 06 工作台 ③ 语音合成 =====
old=storage.findBoard('09 · 工作台 ③ 语音合成'); if(old) old.remove();
p=storage.pos(0,1);
b=storage.board('09 · 工作台 ③ 语音合成',p.x,p.y,1280,840);
storage.wb(b,3,{status:'语音就绪',statusKind:'ok',maxReady:4,lockHint:'⑤ 需字幕时间轴完成',
  stepState:{kind:'ok',text:'已完成',detail:'21 句 · 合计 58.4 秒 · 最长单句 4.02 秒'}});

// 左：台词列表
R(b,264,132,700,640,{fill:T.card,stroke:T.line,r:12,name:'台词清单'});
X(b,284,152,'台词清单',{size:13,w:500});
X(b,284,174,'共 21 句 · 合计 58.4 秒',{size:11,c:T.fg3});
X(b,880,153,'全部重录',{size:12,c:T.fg2});
R(b,284,196,660,1,{fill:T.line});
const ls=[
 ['p01/0','旁白','mute','你有没有想过，植物是怎么吃饭的？','3.24'],
 ['p01/1','旁白','mute','答案，藏在一片叶子里。','2.10'],
 ['p02/0','小叶子','accent','嗨，我就是那片叶子。','2.36'],
 ['p02/1','旁白','mute','叶片背面布满气孔，负责呼吸。','3.05'],
 ['p03/0','旁白','mute','那么，能量究竟从何而来？','2.88'],
 ['p03/1','小太阳','accent','当然是我啦！','1.52'],
 ['p03/2','旁白','mute','阳光落在叶片上，故事就此开始。','3.40'],
 ['p04/0','旁白','mute','根从土里汲水，叶从空气取碳。','3.12'],
 ['p04/1','小叶子','accent','两样凑齐，就能开工了。','2.64'],
 ['p05/0','旁白','mute','叶绿体把光变成糖，这就是光合作用。','4.02']
];
ls.forEach(function(l,i){
  const y=212+i*52;
  R(b,284,y,660,44,{fill:T.input,stroke:T.line,r:8,name:'台词 · '+l[0]});
  X(b,298,y+15,l[0],{size:10,c:T.fg3,mono:true});
  BD(b,352,y+11,l[1],l[2]);
  X(b,442,y+13,l[3],{size:13});
  X(b,790,y+14,l[4]+' 秒',{size:11,c:T.fg2,mono:true});
  X(b,866,y+14,'试听',{size:12,c:T.fg2});
  X(b,906,y+14,'重录',{size:12,c:T.fg2});
});
R(b,284,742,660,1,{fill:T.line});
X(b,284,752,'显示 p01/0–p05/0 · 向下滚动查看其余 11 句',{size:10,c:T.fg3});

// 右：音色配置
R(b,988,132,260,616,{fill:T.card,stroke:T.line,r:12,name:'音色配置'});
X(b,1008,152,'音色配置',{size:13,w:500});
R(b,1008,180,220,1,{fill:T.line});
X(b,1008,196,'doubao-tts · 方舟 Realtime',{size:11,c:T.fg3,mono:true});
const vs=[['旁白','zh_male_chunhou','沉稳男声'],['小太阳','zh_female_kailang','明亮女声'],['小叶子','zh_female_wanwan','清透女声']];
vs.forEach(function(v,i){
  const y=224+i*98;
  R(b,1008,y,220,84,{fill:T.input,stroke:T.line,r:8});
  X(b,1022,y+12,v[0],{size:13,w:500});
  X(b,1022,y+34,v[2],{size:12,c:T.fg2});
  X(b,1022,y+54,v[1],{size:10,c:T.fg3,mono:true});
  X(b,1188,y+12,'试听',{size:12,c:T.fg2});
});
R(b,1008,530,220,1,{fill:T.line});
storage.field(b,1008,548,220,'语速','1.00 ×','');
storage.field(b,1008,620,220,'音量','1.00 ×','');
X(b,1008,700,'时长以 ffprobe 实测为准',{size:11,c:T.fg3});

B(b,1012,790,108,'导出音频','ghost');
B(b,1132,790,116,'下一步 ›','default');
return 'ok';
