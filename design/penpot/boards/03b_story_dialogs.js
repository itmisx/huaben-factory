const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
const old=storage.findBoard('03b · 故事 · 新建 / 基本信息 / 删除'); if(old) old.remove();
const p=storage.pos(1,1);
const b=storage.board('03b · 故事 · 新建 / 基本信息 / 删除',p.x,p.y,1280,840);
X(b,56,44,'故事 · 新建 / 基本信息 / 删除',{size:22,w:600});
X(b,56,78,'同一份表单两处使用：新建时为对话框，故事已存在时内嵌于工作台第①步「基本信息」展开态',{size:12,c:T.fg3});

// —— 新建 / 编辑故事 ——
R(b,56,120,660,600,{fill:T.card,stroke:T.lineHi,r:14,name:'表单 · 新建故事 / 基本信息'});
X(b,80,146,'新建故事',{size:18,w:600});
X(b,80,174,'隶属剧集',{size:12,c:T.fg3});
X(b,140,174,'科普系列',{size:12,c:T.fg2});
X(b,610,148,'第 7 话',{size:12,c:T.fg3,mono:true});
R(b,80,202,612,1,{fill:T.line});

F(b,80,222,612,'故事标题','','例如：光合作用是什么');

X(b,80,300,'内容来源',{size:12,c:T.fg2,w:500});
const src=[['一句话命题',true],['粘贴脚本',false],['导入文本文件',false]];
let sx=80;
src.forEach(function(s){
  const w=s[0].length*13+26;
  R(b,sx,322,w,32,{fill:s[1]?T.accentBg:T.input,stroke:s[1]?T.accentLine:T.line,r:7});
  X(b,sx+13,330,s[0],{size:12,c:s[1]?T.accent:T.fg2});
  sx+=w+10;
});
R(b,80,364,612,72,{fill:T.input,stroke:T.line,r:7});
X(b,92,378,'用白板漫画讲清楚植物如何把阳光变成养分',{size:13,c:T.fg});
X(b,92,410,'0 / 200',{size:11,c:T.fg3,mono:true});
X(b,600,410,'提示词将上传云端，请勿含隐私内容',{size:10,c:T.fg3});

X(b,80,458,'目标时长',{size:12,c:T.fg2,w:500});
let dx=80;
[['30 秒',false],['60 秒',true],['90 秒',false],['自定义',false]].forEach(function(d){
  R(b,dx,480,86,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,dx+22,488,d[0],{size:12,c:d[1]?T.accent:T.fg2});
  dx+=94;
});
X(b,468,488,'约 12 格分镜 · 250 字旁白',{size:11,c:T.fg3});

X(b,80,530,'画幅',{size:12,c:T.fg2,w:500});
[['横屏 16:9',true],['竖屏 9:16',false]].forEach(function(d,i){
  R(b,80+i*116,552,106,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,92+i*116,560,d[0],{size:12,c:d[1]?T.accent:T.fg2});
});
X(b,332,530,'画风',{size:12,c:T.fg2,w:500});
[['黑白线稿',true],['淡彩点缀',false]].forEach(function(d,i){
  R(b,332+i*116,552,106,32,{fill:d[1]?T.accentBg:T.input,stroke:d[1]?T.accentLine:T.line,r:7});
  X(b,346+i*116,560,d[0],{size:12,c:d[1]?T.accent:T.fg2});
});

X(b,80,606,'角色',{size:12,c:T.fg2,w:500});
X(b,80,630,'角色表在创建后由编剧依命题生成，可在第①步调整',{size:11,c:T.fg3});

R(b,80,678,612,1,{fill:T.line});
B(b,492,670,92,'取消','ghost');
B(b,596,670,96,'创建','primary');

// —— 删除故事 ——
R(b,756,120,468,268,{fill:T.card,stroke:T.errLine,r:14,name:'对话框 · 删除故事'});
X(b,780,146,'删除故事',{size:18,w:600});
X(b,780,178,'第 1 话 · 光合作用是什么',{size:13,c:T.fg2});
R(b,780,206,420,72,{fill:T.errBg,stroke:T.errLine,r:8});
X(b,796,220,'将递归删除该故事目录，含 12 格分镜、21 段音频、',{size:12,c:T.fg2});
X(b,796,240,'字幕与已导出的成片。此操作不可撤销。',{size:12,c:T.fg2});
X(b,796,260,'累计已产生费用 ¥0.62，删除不影响已发生的计费。',{size:11,c:T.fg3});
B(b,976,300,92,'取消','ghost');
R(b,1080,300,120,34,{fill:T.err,r:7,name:'btn:删除故事'});
X(b,1108,308,'删除故事',{size:13,c:'#FFFFFF',w:500});
X(b,780,352,'同一剧集下的其它故事不受影响',{size:11,c:T.fg3});

// —— 编辑差异说明 ——
X(b,756,420,'在哪里编辑，改动会波及什么',{size:13,w:500});
R(b,756,444,468,1,{fill:T.line});
const diff=[
 ['编辑入口','工作台第①步顶部「基本信息」，点「展开编辑」就地展开为本表单'],
 ['列表入口','故事列表行菜单「编辑故事信息」= 打开工作台并展开基本信息，不另弹对话框'],
 ['标题','随时可改，不影响已有产物'],
 ['内容来源','改动后需重跑剧本分镜，下游全部失效'],
 ['目标时长','同上；已出图的分镜会被标记为待重算'],
 ['画幅','改动后既有分镜尺寸不符，必须重新出图'],
 ['角色音色','仅影响后续语音合成，已生成音频需手动重录'],
 ['隶属剧集','不可更改；如需转移请用「克隆为新故事」']
];
diff.forEach(function(d,i){
  const y=456+i*40;
  X(b,756,y,d[0],{size:12,c:T.fg2,w:500});
  X(b,756,y+18,d[1],{size:11,c:T.fg3});
  if(i<7) R(b,756,y+32,468,1,{fill:T.line});
});
return 'ok';
