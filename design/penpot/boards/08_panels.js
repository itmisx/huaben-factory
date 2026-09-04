const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
// ===== 05 工作台 ② 分镜画面 =====
let old=storage.findBoard('08 · 工作台 ② 分镜画面'); if(old) old.remove();
let p=storage.pos(2,0);
let b=storage.board('08 · 工作台 ② 分镜画面',p.x,p.y,1280,840);
storage.wb(b,2,{status:'部分完成',statusKind:'warn',running:true,maxReady:3,lockHint:'④⑤ 需画面与语音均完成',
  stepState:{kind:'run',text:'生成中 8/12',progress:0.67,detail:'在途 2 · 失败 1 · 待出图 1'}});
X(b,264,130,'共 12 格 · 已出图 8 · 在途 2 · 失败 1 · 待出图 1',{size:12,c:T.fg2});
X(b,1090,130,'批量重绘',{size:12,c:T.fg2});
X(b,1176,130,'仅看未完成',{size:12,c:T.fg3});

const grid=[
 ['p01','已完成','ok','84210'],['p02','已完成','ok','19477'],['p03','已完成','ok','84213'],['p04','已完成','ok','55018'],
 ['p05','已完成','ok','73902'],['p06','已完成','ok','41265'],['p07','生成中','run','—'],['p08','失败','err','62001'],
 ['p09','已完成','ok','30884'],['p10','已完成','ok','91736'],['p11','排队中','warn','—'],['p12','待出图','mute','—']
];
grid.forEach(function(g,i){
  const cx=264+(i%4)*252, cy=156+Math.floor(i/4)*206;
  R(b,cx,cy,236,190,{fill:T.card,stroke:T.line,r:10,name:'分镜 · '+g[0]});
  // 画面占位（白板风：白底）
  const done=g[2]==='ok';
  R(b,cx+10,cy+10,216,122,{fill:done?'#F2F3F5':T.input,stroke:T.line,r:6});
  if(done){
    R(b,cx+38,cy+40,60,44,{stroke:'#8A8F98',sw:2,r:4});
    R(b,cx+118,cy+56,52,28,{stroke:'#8A8F98',sw:2,r:14});
    R(b,cx+60,cy+96,116,3,{fill:'#C9CDD4',r:2});
  } else if(g[2]==='run'){
    // 不确定态：Seedream 同步接口无中间进度，只表达「在途」
    R(b,cx+58,cy+64,120,3,{fill:T.line,r:2});
    R(b,cx+92,cy+64,42,3,{fill:T.run,r:2});
    X(b,cx+80,cy+78,'已提交请求',{size:11,c:T.run});
  } else if(g[2]==='warn'){
    R(b,cx+58,cy+64,120,3,{fill:T.line,r:2});
    R(b,cx+58,cy+64,26,3,{fill:T.warn,r:2});
    X(b,cx+62,cy+78,'限流退避 · 第 2 次重试',{size:11,c:T.warn});
  } else if(g[2]==='err'){
    X(b,cx+70,cy+58,'内容审核未通过',{size:12,c:T.err});
    X(b,cx+82,cy+80,'需改写提示词',{size:11,c:T.fg3});
  } else {
    X(b,cx+96,cy+64,'待出图',{size:12,c:T.fg3});
  }
  X(b,cx+12,cy+142,g[0],{size:11,c:T.fg3,mono:true});
  BD(b,cx+42,cy+139,g[1],g[2]);
  X(b,cx+12,cy+166,'seed '+g[3],{size:11,c:T.fg3,mono:true});
  // 操作随状态变化：从未出图的格不存在「重绘」
  const ACT={ok:'重绘',run:'取消',warn:'取消',err:'改写提示词',mute:'生成'};
  const label=ACT[g[2]], lw=label.length*12;
  X(b,cx+224-lw,cy+166,label,{size:12,c:g[2]==='err'?T.accent:T.fg2});
});
B(b,1012,790,108,'导出分镜','ghost');
B(b,1132,790,116,'下一步 ›','default');

return 'ok';
