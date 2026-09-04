const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge,F=storage.field;
const old=storage.findBoard('02b · 项目 · 新建 / 编辑 / 删除'); if(old) old.remove();
const p=storage.pos(2,0);
const b=storage.board('02b · 项目 · 新建 / 编辑 / 删除',p.x,p.y,1280,840);
X(b,56,44,'项目 · 新建 / 编辑 / 删除',{size:22,w:600});
X(b,56,78,'三个对话框共用一套栅格：标题 20/600、字段间距 24、页脚按钮右对齐',{size:12,c:T.fg3});

// —— 新建项目 ——
R(b,56,120,560,410,{fill:T.card,stroke:T.lineHi,r:14,name:'对话框 · 新建项目'});
X(b,80,146,'新建项目',{size:18,w:600});
X(b,80,174,'项目即一部剧集，创建后可在其下新增故事',{size:12,c:T.fg3});
R(b,80,202,512,1,{fill:T.line});
F(b,80,222,512,'项目名称','','例如：科普系列');
F(b,80,300,512,'简介','','一句话说明这部剧集的题材与受众（选填）');
X(b,80,378,'工作目录',{size:12,c:T.fg2,w:500});
X(b,438,378,'默认',{size:10,c:T.fg3});
R(b,80,400,398,38,{fill:T.input,stroke:T.line,r:7});
X(b,92,411,'~/.huaben-factory/projects/',{size:12,c:T.fg2,mono:true});
B(b,488,400,104,'自定义','default');
X(b,80,448,'不改动即落在应用数据目录 ~/.huaben-factory 下；如需放到外置盘，点「自定义」',{size:11,c:T.fg3});
X(b,80,466,'素材与成片就地留存于该目录，系统不复制文件',{size:11,c:T.fg3});
R(b,80,496,512,1,{fill:T.line});
B(b,392,488,92,'取消','ghost');
B(b,496,488,96,'创建','primary');

// —— 编辑项目 ——
R(b,656,120,560,410,{fill:T.card,stroke:T.lineHi,r:14,name:'对话框 · 编辑项目'});
X(b,680,146,'编辑项目',{size:18,w:600});
X(b,680,174,'工作目录一经绑定不可更改，如需迁移请新建项目',{size:12,c:T.fg3});
R(b,680,202,512,1,{fill:T.line});
F(b,680,222,512,'项目名称','科普系列','');
F(b,680,300,512,'简介','面向中学生的科学常识短片','');
X(b,680,378,'工作目录',{size:12,c:T.fg2,w:500});
R(b,680,400,512,38,{fill:T.surface,stroke:T.line,r:7});
X(b,692,411,'~/Movies/话本/科普系列',{size:12,c:T.fg3,mono:true});
X(b,1136,411,'已锁定',{size:11,c:T.fg3});
X(b,680,448,'目录绑定后不可更改：既有产物均以它为根，改路径会使历史素材失联',{size:11,c:T.fg3});
X(b,680,466,'该项目下已有 6 个故事，其中 1 条已出成片',{size:11,c:T.fg3});
R(b,680,496,512,1,{fill:T.line});
X(b,680,499,'删除项目',{size:12,c:T.err});
B(b,992,488,92,'取消','ghost');
B(b,1096,488,96,'保存','primary');

// —— 删除确认 ——
R(b,56,560,560,236,{fill:T.card,stroke:T.errLine,r:14,name:'对话框 · 删除项目（禁用态）'});
X(b,80,586,'删除项目「科普系列」',{size:18,w:600});
R(b,80,620,512,72,{fill:T.errBg,stroke:T.errLine,r:8});
X(b,96,634,'将解除项目登记，并清理该工作目录下由本应用产生的',{size:12,c:T.fg2});
X(b,96,654,'stories/ 与 project.json；目录内其它文件不受影响。',{size:12,c:T.fg2});
X(b,96,674,'6 个故事及其全部分镜、音频、成片将一并删除。',{size:12,c:T.err});
X(b,80,700,'输入项目名称以确认',{size:12,c:T.fg2,w:500});
R(b,80,722,300,38,{fill:T.input,stroke:T.line,r:7});
X(b,92,733,'科普系列',{size:13,c:T.fg3});
X(b,80,766,'未完全匹配前「删除」保持禁用；回车不触发提交',{size:10,c:T.fg3});
B(b,392,722,92,'取消','ghost');
R(b,496,722,96,34,{fill:T.errBg,stroke:T.errLine,r:7,name:'btn:删除-禁用'});
X(b,524,730,'删除',{size:13,c:T.dis,w:500});

// 说明
X(b,656,560,'交互约定',{size:13,w:500});
R(b,656,584,560,1,{fill:T.line});
const notes=[
 ['新建','预填 ~/.huaben-factory/projects/<id>/，可点「自定义」改到任意位置'],
 ['编辑','仅名称与简介可改；工作目录锁定，避免历史产物失联'],
 ['删除','自定义目录只清本应用产物；默认工作区项目整目录删除'],
 ['防误删','需输入项目名称完全匹配方可提交，回车不触发提交'],
 ['去向','删除后返回项目列表并提示；不提供撤销']
];
notes.forEach(function(n,i){
  const y=602+i*38;
  X(b,656,y,n[0],{size:12,c:T.fg2,w:500});
  X(b,712,y,n[1],{size:12,c:T.fg3});
});
return 'ok';
