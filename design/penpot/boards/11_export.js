const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('11 · 工作台 ⑤ 成片导出'); if(old) old.remove();
const p=storage.pos(2,1);
const b=storage.board('11 · 工作台 ⑤ 成片导出',p.x,p.y,1280,840);
storage.wb(b,5,{status:'已完成',statusKind:'ok',maxReady:5,single:'重新合成',
  stepState:{kind:'ok',text:'已完成',detail:'1920×1080 · 30 fps · 01:01.05 · 18.4 MB · 端到端 04:05'}});

// 播放器
R(b,264,132,700,616,{fill:T.card,stroke:T.line,r:12,name:'成片预览'});
R(b,284,152,660,372,{fill:'#F2F3F5',r:8,name:'画面'});
// 白板风示意
R(b,360,210,150,110,{stroke:'#8A8F98',sw:2,r:6});
R(b,560,240,120,60,{stroke:'#8A8F98',sw:2,r:30});
R(b,724,210,120,110,{stroke:'#8A8F98',sw:2,r:6});
R(b,380,352,470,4,{fill:'#C9CDD4',r:2});
R(b,440,372,350,4,{fill:'#DDE0E4',r:2});
// 字幕条
R(b,384,440,460,44,{fill:'#101319',op:0.86,r:6});
X(b,414,454,'阳光落在叶片上，故事就此开始。',{size:15,c:'#FFFFFF'});
// 播放控制
R(b,284,540,660,4,{fill:T.line,r:2});
R(b,284,540,236,4,{fill:T.accent,r:2});
R(b,514,536,12,12,{fill:T.accent,r:6});
X(b,284,556,'00:21.90',{size:11,c:T.fg2,mono:true});
R(b,388,552,7,7,{fill:T.ok,r:4});
X(b,402,552,'字幕已烧录进画面',{size:11,c:T.fg2});
X(b,516,552,'关闭烧录后此处不显示字幕，字幕随 subtitle.srt 单独导出',{size:11,c:T.fg3});
X(b,888,556,'01:01.05',{size:11,c:T.fg3,mono:true});

R(b,284,592,660,1,{fill:T.line});
X(b,284,610,'成片规格',{size:12,c:T.fg2,w:500});
const spec=[['分辨率','1920 × 1080'],['帧率','30 fps'],['时长','01:01.05'],['编码','H.264 / AAC'],['体积','18.4 MB']];
spec.forEach(function(s,i){
  const x=284+i*134;
  X(b,x,636,s[0],{size:11,c:T.fg3});
  X(b,x,654,s[1],{size:12,mono:true});
});
X(b,284,690,'output/project.mp4',{size:11,c:T.fg3,mono:true});
X(b,460,690,'在访达中显示',{size:11,c:T.fg2});

// 右：阶段耗时
R(b,988,132,260,616,{fill:T.card,stroke:T.line,r:12,name:'阶段耗时'});
X(b,1008,152,'阶段耗时',{size:13,w:500});
X(b,1008,174,'本次完整运行；单步重跑不计入',{size:11,c:T.fg3});
R(b,1008,198,220,1,{fill:T.line});
const st=[['剧本分镜','00:18',18],['分镜画面','01:47',107],['语音合成','00:52',52],
          ['字幕时间轴','00:02',2],['视频合成','01:06',66]];
st.forEach(function(s,i){
  const y=220+i*68;
  R(b,1008,y+4,8,8,{fill:T.ok,r:4});
  X(b,1026,y,s[0],{size:13});
  X(b,1176,y,s[1],{size:13,mono:true});
  R(b,1008,y+26,220,4,{fill:T.line,r:2});
  R(b,1008,y+26,Math.max(4,Math.round(220*s[2]/107)),4,{fill:T.ok,r:2});
  if(i<4) R(b,1008,y+48,220,1,{fill:T.line});
});
R(b,1008,566,220,1,{fill:T.line});
X(b,1008,586,'端到端',{size:13,w:500});
X(b,1164,586,'04:05',{size:14,w:600,mono:true});
X(b,1008,612,'目标 ≤ 3 分钟 · 上限 5 分钟',{size:11,c:T.fg3});
R(b,1008,644,220,1,{fill:T.line});
X(b,1008,664,'缓存命中',{size:13,w:500});
X(b,1180,664,'3 项',{size:13,mono:true});
X(b,1008,688,'3 格分镜命中缓存，未重复请求',{size:11,c:T.fg3});

B(b,880,790,96,'导出字幕','ghost');
B(b,988,790,108,'素材归档','ghost');
B(b,1108,790,140,'另存为…','primary');
return 'ok';
