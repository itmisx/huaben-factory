// ============ 设计令牌 ============
storage.T = {
  bg:'#06070F', surface:'#0B0D15', card:'#12151F', cardHi:'#171B27', input:'#0D1017',
  line:'#1D2231', lineHi:'#2A3143',
  fg:'#E9ECF3', fg2:'#96A0B5', fg3:'#5D6678', dis:'#39414F',
  accent:'#E5484D', accentHi:'#F0605F', accentBg:'#2B1418', accentLine:'#5A2429',
  ok:'#3DD68C', okBg:'#0D2A1D', okLine:'#1C4A34',
  run:'#4A9EFF', runBg:'#0D1E33', runLine:'#1C3A5E',
  warn:'#F5A524', warnBg:'#2A1F0A', warnLine:'#4D3A12',
  err:'#E5484D', errBg:'#2B1418', errLine:'#5A2429',
  F:'Noto Sans SC', M:'JetBrains Mono'
};
// ============ 绘制原语 ============
storage.rect = function(p, x, y, w, h, o) {
  o = o || {};
  const r = penpot.createRectangle();
  p.appendChild(r);
  r.x = p.x + x; r.y = p.y + y; r.resize(w, h);
  r.fills = o.fill ? [{fillColor:o.fill, fillOpacity:(o.op===undefined?1:o.op)}] : [];
  r.strokes = o.stroke ? [{strokeColor:o.stroke, strokeWidth:(o.sw||1), strokeAlignment:'inner', strokeOpacity:1}] : [];
  if (o.r !== undefined) r.borderRadius = o.r;
  r.name = o.name || 'rect';
  return r;
};
storage.txt = function(p, x, y, s, o) {
  o = o || {};
  const T = storage.T;
  const str = String(s);
  if (!str.length) return null;
  const t = penpot.createText(str);
  if (!t) return null;
  p.appendChild(t);
  t.growType = 'auto-width';
  t.fontFamily = o.mono ? T.M : T.F;
  t.fontSize = String(o.size || 14);
  t.fontWeight = String(o.w || 400);
  t.fills = [{fillColor: o.c || T.fg, fillOpacity:1}];
  if (o.lh) t.lineHeight = String(o.lh);
  if (o.ls) t.letterSpacing = String(o.ls);
  if (o.wd) { t.growType='fixed'; t.resize(o.wd, o.ht || 20); t.growType = o.ht ? 'fixed' : 'auto-height'; }
  if (o.align) t.align = o.align;
  t.x = p.x + x; t.y = p.y + y;
  t.name = o.name || ('txt:' + String(s).slice(0,12));
  return t;
};
// 徽标：小圆角块 + 文本
storage.badge = function(p, x, y, label, kind) {
  const T = storage.T;
  const M = {ok:[T.okBg,T.okLine,T.ok], run:[T.runBg,T.runLine,T.run], warn:[T.warnBg,T.warnLine,T.warn],
             err:[T.errBg,T.errLine,T.err], mute:[T.card,T.line,T.fg2], accent:[T.accentBg,T.accentLine,T.accent]};
  const c = M[kind] || M.mute;
  const w = label.replace(/[\x00-\x7F]/g,'').length * 12 + label.replace(/[^\x00-\x7F]/g,'').length * 7 + 18;
  const g = storage.rect(p, x, y, w, 22, {fill:c[0], stroke:c[1], r:5, name:'badge:'+label});
  storage.txt(p, x + 9, y + 4, label, {size:12, c:c[2], w:500});
  return {w:w, h:22};
};
// 按钮
storage.btn = function(p, x, y, w, label, variant) {
  const T = storage.T;
  let fill, stroke, fg;
  if (variant === 'primary') { fill=T.accent; stroke=null; fg='#FFFFFF'; }
  else if (variant === 'ghost') { fill=null; stroke=T.lineHi; fg=T.fg2; }
  else { fill=T.cardHi; stroke=T.lineHi; fg=T.fg; }
  storage.rect(p, x, y, w, 34, {fill:fill, stroke:stroke, r:7, name:'btn:'+label});
  const tw = label.replace(/[^\x00-\x7F]/g,'').length*7.2 + label.replace(/[\x00-\x7F]/g,'').length*13;
  storage.txt(p, x + (w - tw)/2, y + 8, label, {size:13, c:fg, w:500});
  return w;
};
// 输入框
storage.field = function(p, x, y, w, label, value, ph) {
  const T = storage.T;
  storage.txt(p, x, y, label, {size:12, c:T.fg2, w:500});
  storage.rect(p, x, y+22, w, 38, {fill:T.input, stroke:T.line, r:7, name:'input:'+label});
  storage.txt(p, x+12, y+33, value || ph, {size:13, c: value ? T.fg : T.fg3, mono: !!(value||'').match(/^[\x00-\x7F]+$/)});
  return y + 72;
};
// 分区标题
storage.sec = function(p, x, y, label) {
  storage.txt(p, x, y, label, {size:11, c:storage.T.fg3, w:600, ls:1.2});
  return y + 20;
};
// 画板
storage.board = function(name, x, y, w, h, fill) {
  const b = penpot.createBoard();
  b.name = name; b.x = x; b.y = y; b.resize(w, h);
  b.fills = [{fillColor: fill || storage.T.bg, fillOpacity:1}];
  return b;
};
storage.findBoard = function(name){ return penpot.root.children.filter(function(c){return c.name===name;})[0] || null; };
storage.BW = 1280; storage.BH = 840;
storage.pos = function(col, row) { return {x: col*(1280+140), y: row*(840+140)}; };
return 'lib ready: ' + Object.keys(storage).join(',');
