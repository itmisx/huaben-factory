const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('10 · 工作台 ④ 字幕时间轴'); if(old) old.remove();
const p=storage.pos(1,1);
const b=storage.board('10 · 工作台 ④ 字幕时间轴',p.x,p.y,1280,840);
storage.wb(b,4,{status:'时间轴就绪',statusKind:'ok',maxReady:5,
  stepState:{kind:'ok',text:'已完成',detail:'21 条字幕 · 总长 61.05 秒 · 依实测音频时长生成'}});

// 时间轴主区
R(b,264,132,700,368,{fill:T.card,stroke:T.line,r:12,name:'时间轴'});
X(b,284,152,'时间轴',{size:13,w:500});
X(b,284,174,'总长 61.05 秒 · 30 fps · 时长以 ffprobe 实测',{size:11,c:T.fg3});
X(b,700,174,'用于定位与单句试听，不支持整条播放',{size:11,c:T.fg3});
R(b,284,198,660,1,{fill:T.line});

// 标尺
const T0=284, TW=660, DUR=61.05;
for(let s=0;s<=60;s+=5){
  const x=T0+TW*s/DUR;
  R(b,x,212,1,6,{fill:T.lineHi});
  X(b,x-8,222,(s<10?'0':'')+s+'s',{size:9,c:T.fg3,mono:true});
}
// 画面轨
X(b,284,250,'画面',{size:11,c:T.fg3,w:600});
const durs=[4.9,5.2,7.4,5.1,5.8,4.6,3.2,5.0,5.4,4.9,4.7,4.85];
let acc=0.3;
durs.forEach(function(d,i){
  const x=T0+TW*acc/DUR, w=TW*d/DUR-2;
  const on=i===2;
  R(b,x,268,w,30,{fill:on?T.accentBg:T.cardHi,stroke:on?T.accentLine:T.line,r:5,name:'格 p'+(i+1)});
  if(w>28) X(b,x+5,276,'p'+(i<9?'0':'')+(i+1),{size:9,c:on?T.accent:T.fg3,mono:true});
  acc+=d;
});
// 台词轨
X(b,284,314,'台词',{size:11,c:T.fg3,w:600});
const ln=[[0.3,3.24],[3.7,2.10],[6.1,2.36],[8.8,2.88],[12.0,1.52],[13.8,3.40],[17.5,3.12],[21.0,2.60],
          [24.0,3.05],[27.4,2.20],[30.0,2.95],[33.3,2.40],[36.0,3.30],[39.6,2.15],[42.1,2.80],
          [45.2,2.50],[48.0,3.10],[51.4,2.35],[54.0,2.70],[57.0,2.20],[59.5,1.30]];
ln.forEach(function(l,i){
  const x=T0+TW*l[0]/DUR, w=Math.max(4,TW*l[1]/DUR-2);
  const on=i===4;
  R(b,x,332,w,22,{fill:on?T.accent:T.runBg,stroke:on?null:T.runLine,r:4,name:'句'});
});
// 字幕轨
X(b,284,370,'字幕',{size:11,c:T.fg3,w:600});
R(b,284,388,660,44,{fill:T.input,stroke:T.line,r:7});
X(b,300,396,'12.00 → 13.52',{size:10,c:T.fg3,mono:true});
X(b,300,412,'小太阳：当然是我啦！',{size:13});
X(b,822,404,'试听',{size:12,c:T.fg2});
X(b,872,404,'编辑',{size:12,c:T.fg2});
X(b,284,448,'选中 p03/1 · 12.00–13.52s',{size:11,c:T.fg3,mono:true});
X(b,284,466,'点击任意色块即定位并试听该句；整条预览请到第⑤步成片播放器（音画已合成，不会漂移）',{size:11,c:T.fg3});
R(b,T0+TW*12.48/DUR,212,1,220,{fill:T.accent,name:'选中位置指示'});

// SRT 预览
R(b,264,516,700,232,{fill:T.card,stroke:T.line,r:12,name:'SRT 预览'});
X(b,284,536,'字幕预览',{size:13,w:500});
X(b,880,537,'subtitle.srt',{size:11,c:T.fg3,mono:true});
R(b,284,560,660,1,{fill:T.line});
const srt=['4','00:00:08,800 --'+'> 00:00:11,680','那么，能量究竟从何而来？','',
           '5','00:00:12,000 --'+'> 00:00:13,520','小太阳：当然是我啦！'];
srt.forEach(function(s,i){ X(b,284,578+i*22,s,{size:11,c:i%4===2||i%4===3?T.fg:T.fg2,mono:true}); });

// 右：参数
R(b,988,132,260,616,{fill:T.card,stroke:T.line,r:12,name:'时间轴参数'});
X(b,1008,152,'时间轴参数',{size:13,w:500});
R(b,1008,180,220,1,{fill:T.line});
const par=[['片头留白','0.30 秒'],['格间缓冲','0.35 秒'],['成片总长','61.05 秒'],['分镜格数','12 格'],['字幕条数','21 条'],['单行上限','18 字']];
par.forEach(function(k,i){
  const y=200+i*46;
  X(b,1008,y,k[0],{size:12,c:T.fg2});
  X(b,1150,y,k[1],{size:12,mono:true});
  if(i<5) R(b,1008,y+26,220,1,{fill:T.line});
});
R(b,1008,486,220,1,{fill:T.line});
X(b,1008,504,'字幕样式',{size:12,c:T.fg2,w:500});
storage.field(b,1008,528,220,'字号','36 px','');
storage.field(b,1008,600,220,'底部留白','120 px','');
R(b,1008,676,220,52,{fill:T.warnBg,stroke:T.warnLine,r:8});
X(b,1022,690,'字幕由客户端渲染为位图叠加',{size:11,c:T.warn});
X(b,1022,706,'不依赖 FFmpeg 的 libass',{size:11,c:T.fg3});

B(b,1012,790,108,'导出 SRT','ghost');
B(b,1132,790,116,'下一步 ›','default');
return 'ok';
