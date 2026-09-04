const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
const old=storage.findBoard('05 · 降级与空态'); if(old) old.remove();
const p=storage.pos(0,2);
const b=storage.board('05 · 降级与空态',p.x,p.y,1280,840);
X(b,56,44,'降级与空态',{size:22,w:600});
X(b,56,78,'前面各屏画的都是「一切就绪」，这里补齐会真实发生的四种非理想态',{size:12,c:T.fg3});

// ① 未配置凭据
R(b,56,110,584,300,{fill:T.card,stroke:T.line,r:12,name:'态 · 未配置凭据'});
X(b,76,132,'① 未配置 API 凭据',{size:15,w:600});
X(b,76,158,'首启向导可「稍后配置」，因此这是常见入口状态',{size:11,c:T.fg3});
R(b,76,184,544,52,{fill:T.warnBg,stroke:T.warnLine,r:8,name:'常驻提示条'});
R(b,92,205,8,8,{fill:T.warn,r:4});
X(b,110,193,'尚未配置 API 凭据，无法启动生成',{size:13,c:T.fg});
X(b,110,213,'剧本、画面、语音均需凭据；本地已有产物仍可查看与导出',{size:11,c:T.fg3});
X(b,552,203,'去配置',{size:12,c:T.warn});
X(b,76,252,'约束',{size:11,c:T.fg3,w:600,ls:1});
const c1=[['项目 / 故事','可新建、可编辑、可删除，不受影响'],
          ['工作台运行按钮','置灰不可点，hover 提示「需先配置凭据」'],
          ['已有产物','可预览、可试听、可导出，不受影响'],
          ['提示条','常驻于列表页与工作台顶部，配置完成后自动消失']];
c1.forEach(function(r,i){
  const y=272+i*32;
  X(b,76,y,r[0],{size:12,c:T.fg2});
  X(b,220,y,r[1],{size:11,c:T.fg3});
});

// ② FFmpeg 缺失
R(b,672,110,552,300,{fill:T.card,stroke:T.line,r:12,name:'态 · FFmpeg 缺失'});
X(b,692,132,'② FFmpeg 未就绪',{size:15,w:600});
X(b,692,158,'①—④ 步全部可用，只有第⑤步被替换为安装引导',{size:11,c:T.fg3});
R(b,692,184,512,152,{fill:T.input,stroke:T.warnLine,r:8});
R(b,712,206,8,8,{fill:T.warn,r:4});
X(b,730,198,'未检出 FFmpeg，无法合成成片',{size:13});
X(b,712,228,'macOS',{size:11,c:T.fg3,mono:true});
R(b,772,222,300,26,{fill:T.bg,stroke:T.line,r:6});
X(b,784,228,'brew install ffmpeg',{size:11,c:T.fg2,mono:true});
X(b,1090,228,'复制',{size:11,c:T.fg2});
X(b,712,262,'Windows',{size:11,c:T.fg3,mono:true});
R(b,772,256,300,26,{fill:T.bg,stroke:T.line,r:6});
X(b,784,262,'winget install Gyan.FFmpeg',{size:11,c:T.fg2,mono:true});
X(b,1090,262,'复制',{size:11,c:T.fg2});
X(b,712,300,'已安装但未检出？',{size:11,c:T.fg3});
X(b,822,300,'手动指定可执行文件路径',{size:11,c:T.fg2});
B(b,1096,292,108,'重新检测','default');
X(b,692,352,'GUI 进程不继承 shell PATH，探测会额外覆盖 /opt/homebrew/bin 等常见目录',{size:11,c:T.fg3});

// ③ 空项目
R(b,56,440,584,240,{fill:T.card,stroke:T.line,r:12,name:'态 · 尚无项目'});
X(b,76,462,'③ 尚无项目',{size:15,w:600});
R(b,76,494,544,150,{stroke:T.lineHi,r:10});
X(b,340,540,'+',{size:26,c:T.fg3});
X(b,300,578,'尚无项目',{size:14,c:T.fg2});
X(b,236,602,'新建一个项目开始创作，一个项目就是一部剧集',{size:11,c:T.fg3});

// ④ 空故事列表
R(b,672,440,552,240,{fill:T.card,stroke:T.line,r:12,name:'态 · 剧集下尚无故事'});
X(b,692,462,'④ 该剧集下尚无故事',{size:15,w:600});
R(b,692,494,512,150,{stroke:T.lineHi,r:10});
X(b,930,536,'+',{size:26,c:T.fg3});
X(b,890,574,'尚无故事',{size:14,c:T.fg2});
X(b,806,598,'新建第 1 话，从一句话命题或现成脚本开始',{size:11,c:T.fg3});

X(b,56,712,'共同约定：空态与降级态均给出「下一步做什么」的明确动作，不只陈述现状；',{size:12,c:T.fg3});
X(b,56,732,'降级不阻断无关功能——缺凭据不影响浏览与导出，缺 FFmpeg 不影响前四步。',{size:12,c:T.fg3});
return 'ok';
