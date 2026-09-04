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
  X(b,24,88,'项目',{size:11,c:T.fg3,w:600,ls:1});
  X(b,204,84,'+',{size:16,c:T.fg2,name:'新建项目'});
  let y = 108;
  const dot = {ok:T.ok, run:T.run, warn:T.warn, err:T.err};
  storage.PROJ.forEach(function(pr){
    const open = opts.project === pr[0];
    if (open) { R(b,12,y,208,32,{fill:T.cardHi,r:7,name:'项目·展开'});
                R(b,12,y+9,3,14,{fill:T.accent,r:2}); }
    X(b,24,y+9,open?'▾':'▸',{size:10,c:open?T.fg2:T.fg3});
    X(b,40,y+8,pr[0],{size:13,w:open?500:400,c:open?T.fg:T.fg2});
    X(b,196,y+10,String(pr[1]),{size:11,c:T.fg3,mono:true});
    y += 34;
    if (open) {
      storage.STORY.forEach(function(st){
        const on = opts.story === st[1];
        if (on) { R(b,12,y,208,28,{fill:T.accentBg,stroke:T.accentLine,r:6,name:'故事·当前'}); }
        X(b,46,y+8,st[0],{size:10,c:on?T.accent:T.fg3,mono:true});
        X(b,68,y+6,st[1],{size:12,c:on?T.fg:T.fg2,w:on?500:400});
        if (st[2]) R(b,204,y+11,6,6,{fill:dot[st[2]],r:3,name:'状态点'});
        y += 30;
      });
      X(b,46,y+2,'+ 新建故事',{size:11,c:T.fg3});
      y += 26;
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
