// 应用外壳：层级侧栏（项目→故事）+ 顶栏
storage.PROJ = [['科普系列',6],['企业内训',3],['儿童故事',12],['产品说明',2],['历史杂谈',5]];
storage.STORY = [['01','光合作用是什么','ok'],['02','为什么天是蓝的','run'],['03','潮汐从何而来','warn'],
                 ['04','地震的成因',null],['05','疫苗如何生效','err'],['06','黑洞的边界',null]];
storage.shell = function(b, opts) {
  const T=storage.T, R=storage.rect, X=storage.txt;
  R(b,0,0,232,840,{fill:T.surface,name:'侧栏'});
  R(b,231,0,1,840,{fill:T.line});
  // 品牌
  R(b,24,26,26,26,{fill:T.accent,r:7,name:'brand-mark'});
  X(b,33,31,'话',{size:14,w:700,c:'#FFFFFF'});
  X(b,60,30,'话本工厂',{size:15,w:600});
  X(b,60,48,'HUABEN FACTORY',{size:9,c:T.fg3,ls:1.4,mono:true});

  // ── 项目树 ──
  // 两级的记号刻意不同（design/tokens.md「三条硬约定」之一）：
  //   一级是容器，开合由箭头表达，选中只给底色，**不画左侧竖条**；
  //   二级是当前正在看的那一话，左侧 3px 竖条全树至多出现一条。
  X(b,24,88,'项目',{size:11,c:T.fg3,w:600,ls:1});
  X(b,204,84,'+',{size:16,c:T.fg2,name:'新建项目'});
  let y = 108;
  const dot = {ok:T.ok, run:T.run, warn:T.warn, err:T.err};

  // 文件夹图标：图元只有矩形，用「盖片 + 身体」两块拼出轮廓。
  // 形状不随开合变化——开合是箭头的职责。
  function folder(x, yy, c) {
    R(b,x,yy,7,3,{fill:c,r:1,name:'文件夹·盖'});
    R(b,x,yy+2,15,11,{fill:c,r:2,name:'文件夹'});
  }

  storage.PROJ.forEach(function(pr){
    const open = opts.project === pr[0];
    const hov = opts.hoverProject === pr[0];
    if (open || hov) R(b,12,y,208,32,{fill:T.cardHi,r:7,name:open?'项目·选中':'项目·悬停'});
    X(b,24,y+9,open?'▾':'▸',{size:11,c:open?T.fg2:T.fg3,name:'开合箭头'});
    folder(40,y+10,open?T.accent:T.fg3);
    X(b,62,y+8,pr[0],{size:13,w:open?500:400,c:open?T.fg:T.fg2});
    // 数量已移除：树的一级是导航而非统计位，数量在项目页的卡片与信息头上
    if (hov) {
      X(b,182,y+8,'⋯',{size:14,c:T.fg2,name:'更多操作'});
      X(b,202,y+7,'+',{size:15,c:T.fg2,name:'新建故事'});
    }
    y += 34;
    if (open) {
      storage.STORY.forEach(function(st){
        const on = opts.story === st[1];
        const sh = opts.hoverStory === st[1];
        if (on || sh) R(b,27,y,193,28,{fill:T.cardHi,r:6,name:on?'故事·当前':'故事·悬停'});
        if (on) R(b,27,y,3,28,{fill:T.accent,r:2,name:'当前竖条'});
        X(b,46,y+8,st[0],{size:10,c:on?T.accent:T.fg3,mono:true});
        X(b,68,y+6,st[1],{size:12,c:on?T.fg:T.fg2,w:on?500:400});
        // 状态点与「⋯」共用同一个定宽槽位，悬停时后者顶替前者
        if (sh) X(b,199,y+6,'⋯',{size:14,c:T.fg2,name:'更多操作'});
        else if (st[2]) R(b,203,y+11,7,7,{fill:dot[st[2]],r:4,name:'状态点'});
        y += 30;
      });
    }
  });

  // ── 底部：偏好设置 / 运行环境 ──
  R(b,16,640,200,1,{fill:T.line});
  const setOn = opts.nav === 'settings';
  if (setOn) { R(b,12,656,208,36,{fill:T.cardHi,r:7}); R(b,12,664,3,20,{fill:T.accent,r:2}); }
  X(b,28,666,'偏好设置',{size:13,w:setOn?500:400,c:setOn?T.fg:T.fg2});
  R(b,16,726,200,1,{fill:T.line});
  X(b,24,742,'运行环境',{size:11,c:T.fg3,w:600,ls:1});
  const ff = opts.ffmpeg === false;
  R(b,24,764,7,7,{fill: ff?T.warn:T.ok, r:4});
  X(b,38,760,ff ? 'FFmpeg 未就绪' : 'FFmpeg 7.1.1',{size:12,c: ff?T.warn:T.fg2});
  X(b,24,786,'0.1.0 · Wails 3',{size:11,c:T.fg3,mono:true});

  // ── 顶栏 ──
  R(b,232,0,1048,56,{fill:T.bg,name:'顶栏'});
  R(b,232,55,1048,1,{fill:T.line});
  let cx = 264;
  (opts.crumb || []).forEach(function(c, i, arr){
    const last = i === arr.length-1;
    X(b,cx,19,c,{size:13,w:last?500:400,c:last?T.fg:T.fg3});
    cx += c.replace(/[^\x00-\x7F]/g,'').length*7 + c.replace(/[\x00-\x7F]/g,'').length*13.5;
    if (!last) { X(b,cx+8,19,'/',{size:13,c:T.fg3}); cx += 22; }
  });
  return {x:232,y:56,w:1048,h:784,crumbEnd:cx};
};
return 'shell v2 ready';
