const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
const old=storage.findBoard('06 · 工作台 · 基本信息'); if(old) old.remove();
const p=storage.pos(0,0);
const b=storage.board('06 · 工作台 · 基本信息',p.x,p.y,1280,840);
storage.wb(b,0,{status:'分镜就绪',statusKind:'ok',maxReady:3,lockHint:'④⑤ 需画面与语音均完成'});

// 内容区：与①—⑤共用同一块画布
R(b,264,132,660,616,{fill:T.card,stroke:T.line,r:12,name:'基本信息表单'});
X(b,288,154,'基本信息',{size:15,w:500});
X(b,288,180,'这些是第①步的输入；改动后需重跑剧本分镜',{size:11,c:T.fg3});
X(b,830,156,'第 1 话',{size:11,c:T.fg3,mono:true});
R(b,288,206,612,1,{fill:T.line});

F(b,288,224,612,'故事标题','光合作用是什么','');

X(b,288,302,'内容来源',{size:12,c:T.fg2,w:500});
let sx=288;
[['一句话命题',true],['粘贴脚本',false],['导入文本文件',false]].forEach(function(s){
  const w=s[0].length*13+26;
  R(b,sx,324,w,32,{fill:s[1]?T.accentBg:T.input,stroke:s[1]?T.accentLine:T.line,r:7});
  X(b,sx+13,332,s[0],{size:12,c:s[1]?T.accent:T.fg2});
  sx+=w+10;
});
R(b,288,366,612,64,{fill:T.input,stroke:T.line,r:7});
X(b,300,380,'用白板漫画讲清楚植物如何把阳光变成养分，并说明夜间的呼吸作用',{size:13});
X(b,300,406,'29 / 200',{size:11,c:T.fg3,mono:true});
X(b,760,406,'提示词将上传云端，请勿含隐私内容',{size:10,c:T.fg3});

X(b,288,452,'目标时长',{size:12,c:T.fg2,w:500});
let dx=288;
[['30 秒',false],['60 秒',true],['90 秒',false],['自定义',false]].forEach(function(d){
  R(b,dx,474,86,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,dx+22,482,d[0],{size:12,c:d[1]?T.accent:T.fg2});
  dx+=94;
});
X(b,676,482,'已生成 12 格 · 21 句',{size:11,c:T.fg3});

X(b,288,524,'画幅',{size:12,c:T.fg2,w:500});
[['横屏 16:9',true],['竖屏 9:16',false]].forEach(function(d,i){
  R(b,288+i*116,546,106,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,300+i*116,554,d[0],{size:12,c:d[1]?T.accent:T.fg2});
});
X(b,540,524,'画风',{size:12,c:T.fg2,w:500});
[['黑白线稿',true],['淡彩点缀',false]].forEach(function(d,i){
  R(b,540+i*116,546,106,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,554+i*116,554,d[0],{size:12,c:d[1]?T.accent:T.fg2});
});

R(b,288,606,612,1,{fill:T.line});
X(b,288,626,'角色',{size:12,c:T.fg2,w:500});
X(b,288,650,'角色表由编剧依命题自动生成，不在此处配置',{size:12,c:T.fg3});
X(b,288,672,'名称与形象在第①步「剧本分镜」的角色表查看与编辑；音色在第③步绑定',{size:11,c:T.fg3});

// 右栏：改动影响
R(b,948,132,300,616,{fill:T.card,stroke:T.line,r:12,name:'改动影响'});
X(b,972,154,'改动影响',{size:13,w:500});
X(b,972,176,'保存前可预判波及范围',{size:11,c:T.fg3});
R(b,972,200,252,1,{fill:T.line});
const eff=[['标题','无影响','ok'],['内容来源','① 起全部失效','err'],['目标时长','① 起全部失效','err'],
           ['画幅','② 起失效，须重新出图','warn'],['画风','② 起失效，须重新出图','warn'],
           ['角色音色','③ 起失效，音频需重录','warn'],['隶属剧集','不可更改','mute']];
eff.forEach(function(e,i){
  const y=218+i*66;
  X(b,972,y,e[0],{size:12,w:500});
  const M={ok:T.ok,warn:T.warn,err:T.err,mute:T.fg3};
  R(b,972,y+22,7,7,{fill:M[e[2]],r:4});
  X(b,988,y+18,e[1],{size:11,c:M[e[2]]});
  if(i<6) R(b,972,y+44,252,1,{fill:T.line});
});
R(b,972,686,252,1,{fill:T.line});
X(b,972,704,'当前已产出 12 格分镜与 21 段音频',{size:11,c:T.fg3});
X(b,972,722,'改红色项将作废这些产物',{size:11,c:T.err});

// 底栏
X(b,264,800,'配置项不属于流水线阶段，因此无运行状态；保存后由顶部按钮触发重跑',{size:12,c:T.fg3});
B(b,1020,790,100,'放弃修改','ghost');
B(b,1132,790,116,'保存','default');
return 'ok';
