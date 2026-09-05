// 工作台外壳：故事级状态贴面包屑 / 顶栏只放执行 / 底栏为本步状态栏 + 本步操作
storage.wb = function(b, step, o) {
  o = o || {};
  const T=storage.T,R=storage.rect,X=storage.txt,B=storage.btn,BD=storage.badge;
  const sh = storage.shell(b,{nav:'projects',crumb:['项目','科普系列','光合作用是什么'],
                              project:'科普系列',story:'光合作用是什么'});
  // 故事级状态：紧跟故事名，它描述的就是这个故事
  BD(b, sh.crumbEnd + 14, 17, o.status||'分镜就绪', o.statusKind||'ok');

  // ── 顶栏右侧：只有执行 ──
  if (o.running) {
    B(b, 1152, 11, 96, '终止', 'ghost');
  } else if (o.single) {
    B(b, 1104, 11, 144, o.single, 'primary');
  } else {
    B(b, 976, 11, 128, '运行到本步', 'default');
    B(b, 1116, 11, 132, '运行到成片', 'primary');
  }

  // ── 步骤条：左=配置（无状态）│ 右=流水线（有状态）──
  R(b,232,56,1048,52,{fill:T.surface});
  R(b,232,107,1048,1,{fill:T.line});
  const cur0 = step === 0;
  X(b,264,74,'基本信息',{size:13,w:cur0?500:400,c:cur0?T.fg:T.fg2});
  if(cur0) R(b,264,104,52,2,{fill:T.accent,r:1});
  R(b,340,70,1,24,{fill:T.line,name:'配置/流水线 分隔'});
  const steps=['剧本分镜','分镜画面','语音合成','字幕时间轴','成片导出'];
  const num=['①','②','③','④','⑤'];
  const maxReady = o.maxReady || 5;
  // 序号 14px：它既是编号也是层级标记，压到与 13px 正文同级就读不出来。
  // 序号只表达「能不能进」——不随选中变色，那已由底部强调条与标题提亮说明；
  // 执行状态交给名字后面的状态点，两者各管一件事，不重复编码。
  const SD = {ok:T.ok, run:T.run, warn:T.warn, err:T.err};
  let sx=364;
  steps.forEach(function(s,i){
    const n=i+1, lw=s.length*13, w=22+lw+17;
    const cur=n===step, done=n<step, dis=n>maxReady;
    X(b,sx,73,num[i],{size:14,c:dis?T.dis:T.fg3,name:'步骤序号'});
    X(b,sx+22,74,s,{size:13,w:cur?500:400,c:cur?T.fg:dis?T.dis:T.fg2});
    // 状态点跟在步骤名之后：读序是「第几步 · 做什么 · 跑成什么样」
    const d = (o.stepDots||[])[i] || (done?'ok':null);
    R(b,sx+22+lw+8,79,7,7,{fill: dis?T.dis:(SD[d]||T.fg3), r:4, name:'步骤状态点'});
    if(cur) R(b,sx,104,w,2,{fill:T.accent,r:1});
    sx+=w+30;
  });
  if (o.lockHint) X(b,1000,76,o.lockHint,{size:11,c:T.dis});

  // ── 底栏：左=本步状态栏，右=本步操作（各屏自绘）──
  R(b,232,772,1048,1,{fill:T.line});
  R(b,232,773,1048,67,{fill:T.surface});
  if (step === 0) return {x:232,y:108,w:1048,h:664};
  const st = o.stepState || {};
  const DOT = {ok:T.ok, run:T.run, warn:T.warn, err:T.err, mute:T.fg3};
  R(b,264,803,8,8,{fill:DOT[st.kind]||T.fg3, r:4, name:'本步状态点'});
  X(b,282,796,steps[step-1],{size:13,w:500});
  X(b,282+steps[step-1].length*13+10,797,st.text||'',{size:12,c:DOT[st.kind]||T.fg2});
  if (st.progress !== undefined) {
    const px = 282+steps[step-1].length*13+10+(st.text||'').length*12+16;
    R(b,px,805,140,4,{fill:T.line,r:2});
    R(b,px,805,Math.round(140*st.progress),4,{fill:DOT[st.kind]||T.run,r:2});
    if (st.detail) X(b,px+156,798,st.detail,{size:11,c:T.fg3});
  } else if (st.detail) {
    X(b,282+steps[step-1].length*13+10+(st.text||'').length*12+20,798,st.detail,{size:11,c:T.fg3});
  }
  return {x:232,y:108,w:1048,h:664};
};
return 'wb v3 ready';
